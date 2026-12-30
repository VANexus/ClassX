use socl_engine::executor::run_job;
use socl_engine::types::{
    ExecuteJobRequest, ExecutionEvent, Outcome, TargetCandidate, TargetGroup, now_unix_ms,
};
use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering};
use tokio::io::{AsyncBufReadExt, AsyncReadExt, AsyncWriteExt, BufReader};
use tokio::net::TcpListener;
use tokio_util::sync::CancellationToken;

async fn spawn_mock_jwxt<F>(handler: F) -> String
where
    F: Fn(&str, usize) -> (u16, String) + Send + Sync + 'static,
{
    let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let addr = listener.local_addr().unwrap();
    let handler = Arc::new(handler);
    let seq = Arc::new(AtomicUsize::new(0));

    tokio::spawn(async move {
        loop {
            let Ok((mut sock, _)) = listener.accept().await else {
                break;
            };
            let handler = handler.clone();
            let seq = seq.clone();
            tokio::spawn(async move {
                let mut reader = BufReader::new(&mut sock);
                loop {
                    let mut first = String::new();
                    if reader.read_line(&mut first).await.unwrap() == 0 {
                        break;
                    }
                    assert_eq!(first, "POST /jsxsd/xsxkkc/bxxkOper HTTP/1.1\r\n");
                    let mut length = None;
                    loop {
                        let mut line = String::new();
                        if reader.read_line(&mut line).await.unwrap() == 0 {
                            return;
                        }
                        if line == "\r\n" {
                            break;
                        }
                        if let Some(len) = line.strip_prefix("Content-Length: ") {
                            length = Some(len.trim().parse::<usize>().unwrap());
                        }
                    }
                    let mut data = vec![0; length.unwrap()];
                    reader.read_exact(&mut data).await.unwrap();
                    let form = std::str::from_utf8(&data).unwrap();
                    let idx = seq.fetch_add(1, Ordering::AcqRel) + 1;
                    let (code, body) = handler(form, idx);
                    let resp = format!(
                        "HTTP/1.1 {code} OK\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: keep-alive\r\n\r\n{body}",
                        body.len()
                    );
                    if reader.get_mut().write_all(resp.as_bytes()).await.is_err() {
                        break;
                    }
                }
            });
        }
    });

    format!("http://{addr}/jsxsd")
}

#[tokio::test]
async fn speculative_waves_then_full_fallback_to_filled() {
    let base_url = spawn_mock_jwxt(|line, idx| {
        if line.contains("jx0404id=c1") {
            if idx <= 2 {
                (200, r#"{"success":false,"message":"未到选课时间"}"#.into())
            } else {
                (200, r#"{"success":false,"message":"人数已满"}"#.into())
            }
        } else {
            (200, r#"{"success":true,"message":"选课成功"}"#.into())
        }
    })
    .await;

    let req = ExecuteJobRequest {
        require_calibration: false,
        job_id: "job-speculative".into(),
        run_id: "run-spec".into(),
        base_url,
        jsessionid: std::process::id().to_string(),
        batch_id: "a".repeat(32),
        fire_at_unix_ms: now_unix_ms(),
        lead_ms: 0,
        wave_interval_ms: 15,
        max_waves: 5,
        max_concurrent_groups: 1,
        fallback_on_conflict: false,
        server_offset_ms: 0.0,
        rtt_p50_us: 0,
        groups: vec![TargetGroup {
            group_key: "math".into(),
            candidates: vec![
                TargetCandidate {
                    target_id: "t1".into(),
                    class_id: "c1".into(),
                    endpoint: "bxxkOper".into(),
                    cxxdlx: 1,
                    name: "数理统计A".into(),
                },
                TargetCandidate {
                    target_id: "t2".into(),
                    class_id: "c2".into(),
                    endpoint: "bxxkOper".into(),
                    cxxdlx: 1,
                    name: "数理统计B".into(),
                },
            ],
        }],
    };

    let events = Arc::new(std::sync::Mutex::new(Vec::new()));
    let events_c = events.clone();
    run_job(req, CancellationToken::new(), move |evt| {
        events_c.lock().unwrap().push(evt);
    })
    .await;

    let evts = events.lock().unwrap();
    let not_open = evts
        .iter()
        .filter(|e| {
            matches!(
                e,
                ExecutionEvent::AttemptResult {
                    outcome: Outcome::NotOpenYet,
                    ..
                }
            )
        })
        .count();
    let full = evts
        .iter()
        .filter(|e| {
            matches!(
                e,
                ExecutionEvent::AttemptResult {
                    outcome: Outcome::Full,
                    ..
                }
            )
        })
        .count();
    let filled = evts
        .iter()
        .filter(|e| matches!(e, ExecutionEvent::AttemptResult { outcome: Outcome::Filled, class_id, .. } if class_id == "c2"))
        .count();

    assert_eq!(not_open, 2, "expected 2 NotOpenYet waves");
    assert_eq!(full, 1, "expected 1 Full fallback trigger");
    assert_eq!(filled, 1, "expected candidate c2 to fill");
}

#[tokio::test]
async fn circuit_breaker_trips_on_auth_expired() {
    let base_url = spawn_mock_jwxt(|_, _| (200, "请先登录系统".into())).await;

    let req = ExecuteJobRequest {
        require_calibration: false,
        job_id: "job-auth-fail".into(),
        run_id: "run-auth".into(),
        base_url,
        jsessionid: std::process::id().to_string(),
        batch_id: "b".repeat(32),
        fire_at_unix_ms: now_unix_ms(),
        lead_ms: 0,
        wave_interval_ms: 15,
        max_waves: 5,
        max_concurrent_groups: 1,
        fallback_on_conflict: false,
        server_offset_ms: 0.0,
        rtt_p50_us: 0,
        groups: vec![TargetGroup {
            group_key: "eng".into(),
            candidates: vec![TargetCandidate {
                target_id: "t1".into(),
                class_id: "e1".into(),
                endpoint: "bxxkOper".into(),
                cxxdlx: 1,
                name: "职场英语".into(),
            }],
        }],
    };

    let events = Arc::new(std::sync::Mutex::new(Vec::new()));
    let events_c = events.clone();
    run_job(req, CancellationToken::new(), move |evt| {
        events_c.lock().unwrap().push(evt);
    })
    .await;

    let evts = events.lock().unwrap();
    let tripped = evts
        .iter()
        .any(|e| matches!(e, ExecutionEvent::CircuitTripped { .. }));
    let finished_failed = evts
        .iter()
        .any(|e| matches!(e, ExecutionEvent::JobFinished { status, .. } if status == "failed"));
    assert!(tripped, "expected circuit breaker to trip");
    assert!(finished_failed, "expected job to finish as failed");
}

#[tokio::test]
async fn scheduled_jobs_reject_missing_clock_even_if_host_time_has_passed() {
    let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let req: ExecuteJobRequest = serde_json::from_value(serde_json::json!({
        "require_calibration":true,"job_id":"test","base_url":format!("http://{}",listener.local_addr().unwrap()),
        "jsessionid":"test","batch_id":"a".repeat(32),"fire_at_unix_ms":now_unix_ms()-2000,
        "groups":[{"group_key":"test","candidates":[{"target_id":"1","class_id":"123","endpoint":"bxxkOper","name":"test","cxxdlx":1}]}]
    })).unwrap();
    let failure = Arc::new(AtomicUsize::new(0));
    let seen = failure.clone();
    run_job(req, CancellationToken::new(), move |ev| match ev {
        ExecutionEvent::ClockUnavailable { .. } => {
            seen.fetch_add(1, Ordering::SeqCst);
        }
        ExecutionEvent::JobFinished { status, .. } => assert_eq!(status, "failed"),
        _ => panic!("unconfirmed clock allowed execution"),
    })
    .await;
    assert_eq!(failure.load(Ordering::SeqCst), 1);
    assert!(
        tokio::time::timeout(std::time::Duration::from_millis(30), listener.accept())
            .await
            .is_err()
    );
}

#[tokio::test]
async fn scheduled_job_waits_for_campus_even_if_host_is_23_seconds_ahead() {
    let first = Arc::new(std::sync::atomic::AtomicI64::new(0));
    let stamp = first.clone();
    let url = spawn_mock_jwxt(move |_, _| {
        stamp.store(now_unix_ms(), Ordering::SeqCst);
        (200, r#"{"success":false,"message":"人数已满"}"#.into())
    })
    .await;
    let due = now_unix_ms() + 350;
    let req: ExecuteJobRequest = serde_json::from_value(serde_json::json!({
        "require_calibration":true,"job_id":"offset","base_url":url,
        "jsessionid":std::process::id().to_string(),"batch_id":"a".repeat(32),
        "fire_at_unix_ms":due-23000,"server_offset_ms":-23000,"rtt_p50_us":1000,
        "max_waves":1,
        "groups":[{"group_key":"test","candidates":[{"target_id":"1","class_id":"123","endpoint":"bxxkOper","name":"test","cxxdlx":1}]}]
    })).unwrap();
    let warmed = Arc::new(std::sync::atomic::AtomicI64::new(0));
    let ready = warmed.clone();
    run_job(req, CancellationToken::new(), move |event| {
        if let ExecutionEvent::WarmupReady {
            at_unix_ms, groups, ..
        } = event
        {
            assert_eq!(groups, 1);
            ready.store(at_unix_ms, Ordering::SeqCst);
        }
    })
    .await;
    assert!(
        (1..due - 50).contains(&warmed.load(Ordering::SeqCst)),
        "connection was not ready before submission"
    );
    let delta = first.load(Ordering::SeqCst) - due;
    assert!(
        (-20..=250).contains(&delta),
        "incorrect offset handling {delta} ms"
    );
}
