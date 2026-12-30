use crate::clock::{self, Clock, SystemClock};
use crate::pool::{RawHttpConn, SubmitTransport, bake_request, parse_http_target};
pub use crate::reply::classify_response;
use crate::types::{ExecuteJobRequest, ExecutionEvent, Outcome, now_unix_ms};
use std::sync::Arc;
use std::sync::atomic::{AtomicBool, AtomicUsize, Ordering};
use std::time::{Duration, Instant};
use tokio::sync::{Mutex, Semaphore};
use tokio_util::sync::CancellationToken;

/// Default process-wide cap on concurrent outbound HTTP submissions across all jobs.
pub const DEFAULT_GLOBAL_INFLIGHT: usize = 32;

pub fn global_inflight_limit() -> usize {
    std::env::var("ENGINE_MAX_INFLIGHT")
        .ok()
        .and_then(|v| v.parse::<usize>().ok())
        .map(|n| n.clamp(1, 256))
        .unwrap_or(DEFAULT_GLOBAL_INFLIGHT)
}

pub async fn run_job<F>(req: ExecuteJobRequest, cancel: CancellationToken, emit: F)
where
    F: Fn(ExecutionEvent) + Send + Sync + 'static,
{
    let global_sem = Arc::new(Semaphore::new(global_inflight_limit()));
    run_prepared(req, cancel, Vec::new(), global_sem, emit).await
}

pub(crate) async fn run_prepared<F>(
    req: ExecuteJobRequest,
    cancel: CancellationToken,
    warm: Vec<RawHttpConn>,
    global_sem: Arc<Semaphore>,
    emit: F,
) where
    F: Fn(ExecutionEvent) + Send + Sync + 'static,
{
    let target = match parse_http_target(&req.base_url) {
        Ok(t) => t,
        Err(_) => {
            emit(ExecutionEvent::CircuitTripped {
                job_id: req.job_id.clone(),
                reason: "不支持的教务地址".into(),
                at_unix_ms: now_unix_ms(),
            });
            emit(ExecutionEvent::JobFinished {
                job_id: req.job_id,
                status: "failed".into(),
                at_unix_ms: now_unix_ms(),
            });
            return;
        }
    };

    if req.groups.is_empty() || req.groups.iter().any(|g| g.candidates.is_empty()) {
        emit(ExecutionEvent::CircuitTripped {
            job_id: req.job_id.clone(),
            reason: "志愿组不能为空".into(),
            at_unix_ms: now_unix_ms(),
        });
        emit(ExecutionEvent::JobFinished {
            job_id: req.job_id,
            status: "failed".into(),
            at_unix_ms: now_unix_ms(),
        });
        return;
    }

    // Pre-bake all candidate frames before any sleep/warm-up so invalid params fail fast once.
    let mut baked_groups = Vec::with_capacity(req.groups.len());
    for group in &req.groups {
        let mut baked_cands = Vec::with_capacity(group.candidates.len());
        for cand in &group.candidates {
            match bake_request(
                &target,
                &cand.endpoint,
                &cand.class_id,
                &req.jsessionid,
                &req.batch_id,
                cand.cxxdlx,
            ) {
                Ok(frame) => baked_cands.push((cand.clone(), frame)),
                Err(_) => {
                    emit(ExecutionEvent::CircuitTripped {
                        job_id: req.job_id.clone(),
                        reason: "提交参数无效".into(),
                        at_unix_ms: now_unix_ms(),
                    });
                    emit(ExecutionEvent::JobFinished {
                        job_id: req.job_id,
                        status: "failed".into(),
                        at_unix_ms: now_unix_ms(),
                    });
                    return;
                }
            }
        }
        baked_groups.push((group.group_key.clone(), baked_cands));
    }

    let mut server_offset_ms = req.server_offset_ms;
    let mut rtt_p50_us = req.rtt_p50_us;
    let remaining_ms = req.fire_at_unix_ms - now_unix_ms();

    if !req.require_calibration && remaining_ms > 4000 && req.rtt_p50_us == 0 {
        if let Ok(Ok(cal)) = tokio::time::timeout(
            Duration::from_millis(3500),
            clock::calibrate(&req.base_url, 22),
        )
        .await
        {
            server_offset_ms = cal.server_offset_ms;
            rtt_p50_us = cal.rtt_p50_us;
            emit(ExecutionEvent::ClockSample {
                job_id: req.job_id.clone(),
                server_offset_ms: cal.server_offset_ms,
                rtt_p50_us: cal.rtt_p50_us,
                rtt_p99_us: cal.rtt_p99_us,
                jitter_us: cal.jitter_us,
                at_unix_ms: now_unix_ms(),
            });
        }
    }

    if (req.require_calibration || remaining_ms > 0)
        && (rtt_p50_us == 0
            || rtt_p50_us > 250_000
            || !server_offset_ms.is_finite()
            || server_offset_ms.abs() > 30_000.0)
    {
        emit(ExecutionEvent::ClockUnavailable {
            job_id: req.job_id.clone(),
            at_unix_ms: now_unix_ms(),
        });
        emit(ExecutionEvent::JobFinished {
            job_id: req.job_id,
            status: "failed".into(),
            at_unix_ms: now_unix_ms(),
        });
        return;
    }

    let adjust_ms = server_offset_ms + (rtt_p50_us as f64 / 2000.0) + req.lead_ms as f64;
    let target_unix_ms = (req.fire_at_unix_ms as f64 - adjust_ms).round() as i64;
    let before = target_unix_ms - now_unix_ms();
    if before > 500 {
        tokio::select! {
            _ = cancel.cancelled() => {
                emit(ExecutionEvent::JobFinished {
                    job_id: req.job_id,
                    status: "cancelled".into(),
                    at_unix_ms: now_unix_ms(),
                });
                return;
            }
            _ = tokio::time::sleep(Duration::from_millis((before - 500) as u64)) => {}
        }
    }

    let count = baked_groups
        .len()
        .min(req.max_concurrent_groups.clamp(1, 8));
    let mut ready = warm;
    let budget = (target_unix_ms - now_unix_ms() - 10).clamp(0, 450) as u64;
    if budget > 0 && ready.len() < count {
        let mut connections = tokio::task::JoinSet::new();
        for _ in ready.len()..count {
            let mut conn = RawHttpConn::new(target.clone());
            connections.spawn(async move { conn.warm_up().await.ok().map(|_| conn) });
        }
        let _ = tokio::time::timeout(Duration::from_millis(budget), async {
            while let Some(value) = tokio::select! {
                _ = cancel.cancelled() => None,
                next = connections.join_next() => next,
            } {
                if let Ok(Some(conn)) = value {
                    ready.push(conn);
                }
            }
        })
        .await;
    }
    if cancel.is_cancelled() {
        emit(ExecutionEvent::JobFinished {
            job_id: req.job_id,
            status: "cancelled".into(),
            at_unix_ms: now_unix_ms(),
        });
        return;
    }
    if !ready.is_empty() {
        emit(ExecutionEvent::WarmupReady {
            job_id: req.job_id.clone(),
            groups: ready.len(),
            candidates: baked_groups.iter().map(|(_, c)| c.len()).sum(),
            at_unix_ms: now_unix_ms(),
        });
    }

    let wait_ms = target_unix_ms - now_unix_ms();
    if wait_ms > 0 {
        let fire_instant = Instant::now() + Duration::from_millis(wait_ms as u64);
        if wait_ms > 3 {
            tokio::select! {
                _ = cancel.cancelled() => {
                    emit(ExecutionEvent::JobFinished {
                        job_id: req.job_id,
                        status: "cancelled".into(),
                        at_unix_ms: now_unix_ms(),
                    });
                    return;
                }
                _ = tokio::time::sleep(Duration::from_millis((wait_ms - 2) as u64)) => {}
            }
        }
        // Yield cooperatively for the final <=2ms instead of busy-spinning a Tokio worker.
        while Instant::now() < fire_instant {
            if cancel.is_cancelled() {
                emit(ExecutionEvent::JobFinished {
                    job_id: req.job_id,
                    status: "cancelled".into(),
                    at_unix_ms: now_unix_ms(),
                });
                return;
            }
            tokio::task::yield_now().await;
        }
    }

    let clock: Arc<dyn Clock> = Arc::new(SystemClock);
    let ready_pool = Arc::new(Mutex::new(ready));
    let target_clone = target.clone();
    let make_transport = Arc::new(move |conn: Option<RawHttpConn>| -> Box<dyn SubmitTransport> {
        Box::new(conn.unwrap_or_else(|| RawHttpConn::new(target_clone.clone())))
    });

    execute_baked_groups(
        req.job_id,
        baked_groups,
        req.wave_interval_ms.max(10),
        req.max_waves.clamp(1, 50),
        req.max_concurrent_groups.clamp(1, 8),
        req.fallback_on_conflict,
        cancel,
        global_sem,
        clock,
        ready_pool,
        make_transport,
        emit,
    )
    .await;
}

/// Core testable group/candidate/wave execution engine parameterized over Clock and SubmitTransport.
#[allow(clippy::too_many_arguments)]
pub async fn execute_baked_groups<F, TFactory>(
    job_id: String,
    baked_groups: Vec<(String, Vec<(crate::types::TargetCandidate, bytes::Bytes)>)>,
    wave_interval_ms: u64,
    max_waves: usize,
    max_concurrent_groups: usize,
    fallback_on_conflict: bool,
    cancel: CancellationToken,
    global_sem: Arc<Semaphore>,
    clock: Arc<dyn Clock>,
    ready_pool: Arc<Mutex<Vec<RawHttpConn>>>,
    make_transport: Arc<TFactory>,
    emit: F,
) -> String
where
    F: Fn(ExecutionEvent) + Send + Sync + 'static,
    TFactory: Fn(Option<RawHttpConn>) -> Box<dyn SubmitTransport> + Send + Sync + 'static,
{
    let emit = Arc::new(emit);
    let total_groups = baked_groups.len();
    let circuit_open = Arc::new(AtomicBool::new(false));
    let completed_groups = Arc::new(AtomicUsize::new(0));
    let job_sem = Arc::new(Semaphore::new(max_concurrent_groups.clamp(1, 8)));
    let wave_interval = Duration::from_millis(wave_interval_ms.max(10));

    let mut handles = Vec::with_capacity(total_groups);
    for (group_key, candidates) in baked_groups {
        let job_sem = job_sem.clone();
        let global_sem = global_sem.clone();
        let ready_pool = ready_pool.clone();
        let make_transport = make_transport.clone();
        let job_id = job_id.clone();
        let emit = emit.clone();
        let cancel = cancel.clone();
        let circuit_open = circuit_open.clone();
        let completed_groups = completed_groups.clone();
        let clock = clock.clone();

        handles.push(tokio::spawn(async move {
            let _job_permit = tokio::select! {
                _ = cancel.cancelled() => return,
                p = job_sem.acquire_owned() => match p {
                    Ok(v) => v,
                    Err(_) => return,
                },
            };
            let _global_permit = tokio::select! {
                _ = cancel.cancelled() => return,
                p = global_sem.acquire_owned() => match p {
                    Ok(v) => v,
                    Err(_) => return,
                },
            };

            // Assign a warmed socket only AFTER holding both semaphore permits.
            let warm_conn = { ready_pool.lock().await.pop() };
            let mut transport = make_transport(warm_conn);

            for (cand, frame) in candidates {
                if cancel.is_cancelled() || circuit_open.load(Ordering::Acquire) {
                    return;
                }
                let mut advance_to_next_candidate = false;

                for wave in 1..=max_waves {
                    if cancel.is_cancelled() || circuit_open.load(Ordering::Acquire) {
                        return;
                    }
                    emit(ExecutionEvent::WaveFired {
                        job_id: job_id.clone(),
                        group_key: group_key.clone(),
                        class_id: cand.class_id.clone(),
                        wave,
                        at_unix_ms: clock.now_unix_ms(),
                    });

                    let t0 = clock.monotonic_now();
                    match transport.send_baked(&frame).await {
                        Ok(resp) => {
                            let latency_us = t0.elapsed().as_micros() as u64;
                            let (success, outcome, message) =
                                classify_response(resp.status_code, &resp.body);

                            emit(ExecutionEvent::AttemptResult {
                                job_id: job_id.clone(),
                                group_key: group_key.clone(),
                                target_id: cand.target_id.clone(),
                                class_id: cand.class_id.clone(),
                                wave,
                                status_code: resp.status_code,
                                success,
                                outcome,
                                message: message.clone(),
                                latency_us,
                                at_unix_ms: clock.now_unix_ms(),
                            });

                            match outcome {
                                Outcome::Filled => {
                                    completed_groups.fetch_add(1, Ordering::AcqRel);
                                    emit(ExecutionEvent::GroupCompleted {
                                        job_id: job_id.clone(),
                                        group_key: group_key.clone(),
                                        class_id: cand.class_id.clone(),
                                        at_unix_ms: clock.now_unix_ms(),
                                    });
                                    return;
                                }
                                Outcome::NotOpenYet => {
                                    if wave < max_waves {
                                        tokio::select! {
                                            _ = cancel.cancelled() => return,
                                            _ = clock.sleep(wave_interval) => {}
                                        }
                                    }
                                }
                                Outcome::Full => {
                                    advance_to_next_candidate = true;
                                    break;
                                }
                                Outcome::Conflict if fallback_on_conflict => {
                                    advance_to_next_candidate = true;
                                    break;
                                }
                                Outcome::AuthExpired | Outcome::RateLimited => {
                                    if !circuit_open.swap(true, Ordering::AcqRel) {
                                        emit(ExecutionEvent::CircuitTripped {
                                            job_id: job_id.clone(),
                                            reason: format!("{outcome:?}: {message}"),
                                            at_unix_ms: clock.now_unix_ms(),
                                        });
                                    }
                                    return;
                                }
                                _ => {
                                    return;
                                }
                            }
                        }
                        Err(_) => {
                            let latency_us = t0.elapsed().as_micros() as u64;
                            emit(ExecutionEvent::AttemptResult {
                                job_id: job_id.clone(),
                                group_key: group_key.clone(),
                                target_id: cand.target_id.clone(),
                                class_id: cand.class_id.clone(),
                                wave,
                                status_code: 0,
                                success: false,
                                outcome: Outcome::TransportError,
                                message: "网络异常，提交结果未知，请核对已选课表".into(),
                                latency_us,
                                at_unix_ms: clock.now_unix_ms(),
                            });
                            // A POST may have committed before the connection dropped. Never replay.
                            return;
                        }
                    }
                }

                if !advance_to_next_candidate {
                    return;
                }
            }
        }));
    }

    for h in handles {
        let _ = h.await;
    }

    // Never mask partial or complete fills with circuit_open or cancel.
    let done = completed_groups.load(Ordering::Acquire);
    let status = if total_groups > 0 && done == total_groups {
        "succeeded"
    } else if done > 0 {
        "partial"
    } else if cancel.is_cancelled() {
        "cancelled"
    } else {
        "failed"
    };

    emit(ExecutionEvent::JobFinished {
        job_id,
        status: status.to_string(),
        at_unix_ms: clock.now_unix_ms(),
    });
    status.to_string()
}
