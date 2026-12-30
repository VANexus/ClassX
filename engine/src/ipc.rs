use crate::clock;
use crate::executor;
use crate::pool::{RawHttpConn, parse_http_target};
use crate::types::{
    CalibrateRequest, ExecuteJobRequest, ExecutionEvent, HealthResponse, JobStatusResponse,
    SequencedEvent, WarmRequest, now_unix_ms,
};
use axum::extract::{Path, Query, State};
use axum::http::StatusCode;
use axum::response::sse::{Event, KeepAlive, Sse};
use axum::routing::{get, post};
use axum::{Json, Router};
use futures_util::stream::Stream;
use serde::Deserialize;
use std::collections::HashMap;
use std::convert::Infallible;
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};
use tokio::sync::{Notify, Semaphore};
use tokio_util::sync::CancellationToken;

const MAX_WARM_SOCKETS: usize = 128;
const WARM_TTL: Duration = Duration::from_secs(5);
const TOMBSTONE_TTL: Duration = Duration::from_secs(60);
const FINISHED_JOB_TTL: Duration = Duration::from_secs(600);

struct WarmEntry {
    base_url: String,
    conns: Vec<RawHttpConn>,
    expires_at: Instant,
}

struct JobLog {
    events: Vec<SequencedEvent>,
    next_seq: u64,
    finished_status: Option<String>,
    finished_at: Option<Instant>,
    acked: bool,
}

struct JobChannel {
    run_id: String,
    created_at_ms: i64,
    cancel: CancellationToken,
    notify: Arc<Notify>,
    log: Mutex<JobLog>,
}

impl JobChannel {
    fn new(run_id: String) -> Self {
        Self {
            run_id,
            created_at_ms: now_unix_ms(),
            cancel: CancellationToken::new(),
            notify: Arc::new(Notify::new()),
            log: Mutex::new(JobLog {
                events: Vec::new(),
                next_seq: 1,
                finished_status: None,
                finished_at: None,
                acked: false,
            }),
        }
    }

    fn append(&self, event: ExecutionEvent) -> u64 {
        let mut log = self.log.lock().unwrap();
        let seq = log.next_seq;
        log.next_seq += 1;
        if let ExecutionEvent::JobFinished { ref status, .. } = event {
            log.finished_status = Some(status.clone());
            log.finished_at = Some(Instant::now());
        }
        log.events.push(SequencedEvent { seq, event });
        drop(log);
        self.notify.notify_waiters();
        seq
    }

    fn status(&self, job_id: &str) -> JobStatusResponse {
        let log = self.log.lock().unwrap();
        let last_seq = log.next_seq.saturating_sub(1);
        let state = if log.finished_status.is_some() {
            "finished"
        } else {
            "running"
        };
        JobStatusResponse {
            job_id: job_id.to_string(),
            run_id: self.run_id.clone(),
            state: state.to_string(),
            last_seq,
            finished_status: log.finished_status.clone(),
            acked: log.acked,
            created_at_ms: self.created_at_ms,
        }
    }
}

#[derive(Clone)]
pub struct AppState {
    started_at: Instant,
    global_sem: Arc<Semaphore>,
    // Strict lock ordering: always lock `jobs` -> `warm` -> `scoped_tombstones` -> `wildcard_tombstones`.
    jobs: Arc<Mutex<HashMap<String, Arc<JobChannel>>>>,
    warm: Arc<Mutex<HashMap<String, WarmEntry>>>,
    scoped_tombstones: Arc<Mutex<HashMap<(String, String), Instant>>>,
    wildcard_tombstones: Arc<Mutex<HashMap<String, Instant>>>,
    shutting_down: Arc<std::sync::atomic::AtomicBool>,
}

impl Default for AppState {
    fn default() -> Self {
        Self {
            started_at: Instant::now(),
            global_sem: Arc::new(Semaphore::new(executor::global_inflight_limit())),
            jobs: Arc::new(Mutex::new(HashMap::new())),
            warm: Arc::new(Mutex::new(HashMap::new())),
            scoped_tombstones: Arc::new(Mutex::new(HashMap::new())),
            wildcard_tombstones: Arc::new(Mutex::new(HashMap::new())),
            shutting_down: Arc::new(std::sync::atomic::AtomicBool::new(false)),
        }
    }
}

impl AppState {
    pub fn spawn_sweeper(&self) {
        let state = self.clone();
        tokio::spawn(async move {
            let mut interval = tokio::time::interval(Duration::from_secs(10));
            loop {
                interval.tick().await;
                state.sweep_expired();
            }
        });
    }

    pub fn sweep_expired(&self) {
        let now = Instant::now();
        {
            let mut jobs = self.jobs.lock().unwrap();
            jobs.retain(|_, chan| {
                let log = chan.log.lock().unwrap();
                match log.finished_at {
                    Some(t) if log.acked || now.duration_since(t) >= FINISHED_JOB_TTL => false,
                    _ => true,
                }
            });
        }
        {
            let mut warm = self.warm.lock().unwrap();
            warm.retain(|_, entry| entry.expires_at > now);
        }
        {
            let mut ts = self.scoped_tombstones.lock().unwrap();
            ts.retain(|_, exp| *exp > now);
        }
        {
            let mut ts = self.wildcard_tombstones.lock().unwrap();
            ts.retain(|_, exp| *exp > now);
        }
    }

    pub fn begin_shutdown(&self) {
        self.shutting_down
            .store(true, std::sync::atomic::Ordering::Release);
        let active: Vec<CancellationToken> = self
            .jobs
            .lock()
            .unwrap()
            .values()
            .map(|c| c.cancel.clone())
            .collect();
        for tok in active {
            tok.cancel();
        }
    }

    pub async fn drain(&self, timeout: Duration) {
        let deadline = Instant::now() + timeout;
        loop {
            let running = self
                .jobs
                .lock()
                .unwrap()
                .values()
                .filter(|c| c.log.lock().unwrap().finished_status.is_none())
                .count();
            if running == 0 || Instant::now() >= deadline {
                return;
            }
            tokio::time::sleep(Duration::from_millis(50)).await;
        }
    }
}

pub fn router(state: AppState) -> Router {
    Router::new()
        .route("/health", get(health))
        .route("/v3/calibrate", post(calibrate))
        .route("/v3/jobs/warm", post(warm_job))
        .route("/v3/jobs/execute", post(execute_job))
        .route("/v3/jobs/{id}", get(get_job_status))
        .route("/v3/jobs/{id}/events", get(job_events))
        .route("/v3/jobs/{id}/cancel", post(cancel_job))
        .route("/v3/jobs/{id}/ack", post(ack_job))
        .with_state(state)
}

async fn health(State(state): State<AppState>) -> Json<HealthResponse> {
    let active_jobs = state
        .jobs
        .lock()
        .unwrap()
        .values()
        .filter(|c| c.log.lock().unwrap().finished_status.is_none())
        .count();
    Json(HealthResponse {
        ok: !state
            .shutting_down
            .load(std::sync::atomic::Ordering::Acquire),
        engine: "socl-engine",
        version: env!("CARGO_PKG_VERSION"),
        active_jobs,
        uptime_ms: state.started_at.elapsed().as_millis() as i64,
    })
}

async fn calibrate(
    Json(req): Json<CalibrateRequest>,
) -> Result<Json<crate::types::CalibrationResult>, (StatusCode, String)> {
    clock::calibrate(&req.target_url, req.samples)
        .await
        .map(Json)
        .map_err(|e| (StatusCode::BAD_GATEWAY, e.to_string()))
}

async fn warm_job(State(state): State<AppState>, Json(req): Json<WarmRequest>) -> StatusCode {
    if state
        .shutting_down
        .load(std::sync::atomic::Ordering::Acquire)
    {
        return StatusCode::SERVICE_UNAVAILABLE;
    }
    let Ok(target) = parse_http_target(&req.base_url) else {
        return StatusCode::BAD_REQUEST;
    };
    let count = req.count.clamp(1, 8);
    let mut conns = Vec::with_capacity(count);
    let mut set = tokio::task::JoinSet::new();
    for _ in 0..count {
        let mut conn = RawHttpConn::new(target.clone());
        set.spawn(async move { conn.warm_up().await.ok().map(|_| conn) });
    }
    let _ = tokio::time::timeout(Duration::from_millis(500), async {
        while let Some(res) = set.join_next().await {
            if let Ok(Some(conn)) = res {
                conns.push(conn);
            }
        }
    })
    .await;
    if conns.is_empty() {
        return StatusCode::SERVICE_UNAVAILABLE;
    }

    // Strict lock order: jobs -> warm.
    let jobs = state.jobs.lock().unwrap();
    if jobs.contains_key(&req.job_id) {
        return StatusCode::CONFLICT;
    }
    let mut warm = state.warm.lock().unwrap();
    let now = Instant::now();
    warm.retain(|_, e| e.expires_at > now);
    let total_sockets: usize = warm.values().map(|e| e.conns.len()).sum();
    if total_sockets + conns.len() > MAX_WARM_SOCKETS {
        return StatusCode::SERVICE_UNAVAILABLE;
    }
    warm.insert(
        req.job_id,
        WarmEntry {
            base_url: req.base_url,
            conns,
            expires_at: now + WARM_TTL,
        },
    );
    StatusCode::NO_CONTENT
}

async fn execute_job(State(state): State<AppState>, Json(req): Json<ExecuteJobRequest>) -> StatusCode {
    if state
        .shutting_down
        .load(std::sync::atomic::Ordering::Acquire)
    {
        return StatusCode::SERVICE_UNAVAILABLE;
    }
    if req.job_id.trim().is_empty()
        || req.run_id.trim().is_empty()
        || req.groups.is_empty()
        || req.groups.iter().any(|g| g.candidates.is_empty())
    {
        return StatusCode::BAD_REQUEST;
    }

    let now = Instant::now();
    // Strict lock order: jobs -> warm -> scoped_tombstones -> wildcard_tombstones.
    let (chan, warm_conns, pre_cancelled) = {
        let mut jobs = state.jobs.lock().unwrap();
        if let Some(existing) = jobs.get(&req.job_id) {
            if existing.run_id == req.run_id {
                return StatusCode::OK;
            }
            // Supersede an already-finished previous run so continuous watch jobs never hit spurious 409s.
            let existing_finished = existing.log.lock().unwrap().finished_status.is_some();
            if !existing_finished {
                return StatusCode::CONFLICT;
            }
            jobs.remove(&req.job_id);
        }
        let chan = Arc::new(JobChannel::new(req.run_id.clone()));
        jobs.insert(req.job_id.clone(), chan.clone());

        let mut warm = state.warm.lock().unwrap();
        let warm_conns = warm
            .remove(&req.job_id)
            .filter(|e| e.expires_at > now && e.base_url == req.base_url)
            .map(|e| e.conns)
            .unwrap_or_default();
        drop(warm);

        let scoped_hit = state
            .scoped_tombstones
            .lock()
            .unwrap()
            .remove(&(req.job_id.clone(), req.run_id.clone()))
            .is_some_and(|exp| exp > now);
        let wild_hit = state
            .wildcard_tombstones
            .lock()
            .unwrap()
            .remove(&req.job_id)
            .is_some_and(|exp| exp > now);
        (chan, warm_conns, scoped_hit || wild_hit)
    };

    if pre_cancelled {
        chan.cancel.cancel();
        chan.append(ExecutionEvent::JobFinished {
            job_id: req.job_id,
            status: "cancelled".into(),
            at_unix_ms: now_unix_ms(),
        });
        return StatusCode::ACCEPTED;
    }

    let global_sem = state.global_sem.clone();
    tokio::spawn(async move {
        let chan_emit = chan.clone();
        executor::run_prepared(req, chan.cancel.clone(), warm_conns, global_sem, move |evt| {
            chan_emit.append(evt);
        })
        .await;
    });

    StatusCode::ACCEPTED
}

async fn get_job_status(
    State(state): State<AppState>,
    Path(id): Path<String>,
) -> Result<Json<JobStatusResponse>, StatusCode> {
    let chan = state
        .jobs
        .lock()
        .unwrap()
        .get(&id)
        .cloned()
        .ok_or(StatusCode::NOT_FOUND)?;
    Ok(Json(chan.status(&id)))
}

#[derive(Deserialize)]
struct CancelQuery {
    #[serde(default)]
    run_id: Option<String>,
}

async fn cancel_job(
    State(state): State<AppState>,
    Path(id): Path<String>,
    Query(query): Query<CancelQuery>,
) -> StatusCode {
    let req_run = query.run_id.filter(|s| !s.is_empty());
    let maybe_chan = {
        let jobs = state.jobs.lock().unwrap();
        if let Some(chan) = jobs.get(&id) {
            match req_run.as_deref() {
                None => Some(chan.clone()),
                Some(rid) if rid == chan.run_id => Some(chan.clone()),
                Some(rid) => {
                    // Record scoped tombstone for an older/not-yet-started run without cancelling the active run.
                    let mut scoped = state.scoped_tombstones.lock().unwrap();
                    scoped.insert((id, rid.to_string()), Instant::now() + TOMBSTONE_TTL);
                    None
                }
            }
        } else if let Some(rid) = req_run {
            let mut scoped = state.scoped_tombstones.lock().unwrap();
            scoped.insert((id, rid), Instant::now() + TOMBSTONE_TTL);
            None
        } else {
            let mut wild = state.wildcard_tombstones.lock().unwrap();
            wild.insert(id, Instant::now() + TOMBSTONE_TTL);
            None
        }
    };
    if let Some(chan) = maybe_chan {
        chan.cancel.cancel();
    }
    StatusCode::OK
}

async fn ack_job(State(state): State<AppState>, Path(id): Path<String>) -> StatusCode {
    let mut jobs = state.jobs.lock().unwrap();
    let Some(chan) = jobs.get(&id).cloned() else {
        return StatusCode::NOT_FOUND;
    };
    {
        let mut log = chan.log.lock().unwrap();
        if log.finished_status.is_none() {
            return StatusCode::CONFLICT;
        }
        log.acked = true;
    }
    jobs.remove(&id);
    StatusCode::NO_CONTENT
}

#[derive(Deserialize)]
struct EventsQuery {
    #[serde(default)]
    after_seq: u64,
}

async fn job_events(
    State(state): State<AppState>,
    Path(id): Path<String>,
    Query(query): Query<EventsQuery>,
) -> Result<Sse<impl Stream<Item = Result<Event, Infallible>>>, StatusCode> {
    let chan = state
        .jobs
        .lock()
        .unwrap()
        .get(&id)
        .cloned()
        .ok_or(StatusCode::NOT_FOUND)?;

    let stream = futures_util::stream::unfold(
        (chan, query.after_seq, false),
        |(chan, mut cursor, done)| async move {
            if done {
                return None;
            }
            loop {
                let notify = chan.notify.clone();
                let notified = notify.notified();
                tokio::pin!(notified);
                // Register waiter BEFORE reading log so no notify_waiters() can be missed.
                notified.as_mut().enable();
                let (batch, finished) = {
                    let log = chan.log.lock().unwrap();
                    let batch: Vec<SequencedEvent> = log
                        .events
                        .iter()
                        .filter(|e| e.seq > cursor)
                        .cloned()
                        .collect();
                    (batch, log.finished_status.is_some())
                };
                if !batch.is_empty() {
                    let mut out = Vec::with_capacity(batch.len());
                    let mut saw_finish = false;
                    for evt in batch {
                        cursor = evt.seq;
                        if matches!(evt.event, ExecutionEvent::JobFinished { .. }) {
                            saw_finish = true;
                        }
                        let data = serde_json::to_string(&evt).unwrap_or_else(|_| "{}".into());
                        out.push(Ok::<Event, Infallible>(
                            Event::default().id(evt.seq.to_string()).data(data),
                        ));
                    }
                    return Some((futures_util::stream::iter(out), (chan, cursor, saw_finish)));
                }
                if finished {
                    return None;
                }
                notified.await;
            }
        },
    );

    let flat = futures_util::StreamExt::flat_map(stream, |s| s);
    Ok(Sse::new(flat).keep_alive(KeepAlive::new().interval(Duration::from_secs(10))))
}
