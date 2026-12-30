use bytes::Bytes;
use socl_engine::ipc::{AppState, router};
use socl_engine::pool::{PoolError, RawHttpConn, RawHttpResponse, SubmitTransport, parse_http_target};
use socl_engine::types::{
    ExecutionEvent, JobStatusResponse, SequencedEvent, TargetCandidate, now_unix_ms,
};
use std::collections::VecDeque;
use std::future::Future;
use std::pin::Pin;
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::{TcpListener, UnixListener, UnixStream};
use tokio::sync::Semaphore;
use tokio_util::sync::CancellationToken;

async fn uds_request(sock: &std::path::Path, method: &str, path: &str, body: Option<&str>) -> (u16, String) {
    let mut s = UnixStream::connect(sock).await.unwrap();
    let req = if let Some(b) = body {
        format!(
            "{method} {path} HTTP/1.1\r\nHost: engine\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{b}",
            b.len()
        )
    } else {
        format!("{method} {path} HTTP/1.1\r\nHost: engine\r\nConnection: close\r\n\r\n")
    };
    s.write_all(req.as_bytes()).await.unwrap();
    let mut raw = Vec::new();
    tokio::time::timeout(Duration::from_secs(3), s.read_to_end(&mut raw))
        .await
        .expect("HTTP/SSE over UDS must close cleanly")
        .unwrap();
    let text = String::from_utf8_lossy(&raw).into_owned();
    let (head, body) = text.split_once("\r\n\r\n").unwrap_or((&text, ""));
    let code: u16 = head
        .lines()
        .next()
        .unwrap()
        .split_whitespace()
        .nth(1)
        .unwrap()
        .parse()
        .unwrap();
    (code, body.to_string())
}

struct MockTransport {
    responses: Arc<Mutex<VecDeque<Result<RawHttpResponse, PoolError>>>>,
}

impl SubmitTransport for MockTransport {
    fn warm_up(&mut self) -> Pin<Box<dyn Future<Output = Result<(), PoolError>> + Send + '_>> {
        Box::pin(async { Ok(()) })
    }
    fn send_baked(
        &mut self,
        _frame: &Bytes,
    ) -> Pin<Box<dyn Future<Output = Result<RawHttpResponse, PoolError>> + Send + '_>> {
        let next = self
            .responses
            .lock()
            .unwrap()
            .pop_front()
            .unwrap_or_else(|| Err(PoolError::Timeout));
        Box::pin(async move { next })
    }
}

struct FakeClock;
impl socl_engine::clock::Clock for FakeClock {
    fn now_unix_ms(&self) -> i64 {
        1_700_000_000_000
    }
    fn monotonic_now(&self) -> Instant {
        Instant::now()
    }
    fn sleep(&self, _dur: Duration) -> Pin<Box<dyn Future<Output = ()> + Send + '_>> {
        Box::pin(async {})
    }
}

#[tokio::test]
async fn pool_handles_204_and_http10_without_hanging() {
    let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let target = parse_http_target(&format!("http://{}", listener.local_addr().unwrap())).unwrap();
    tokio::spawn(async move {
        let (mut s1, _) = listener.accept().await.unwrap();
        let mut buf = [0u8; 512];
        let _ = s1.read(&mut buf).await.unwrap();
        s1.write_all(b"HTTP/1.1 204 No Content\r\n\r\n").await.unwrap();
        drop(s1);

        let (mut s2, _) = listener.accept().await.unwrap();
        let _ = s2.read(&mut buf).await.unwrap();
        s2.write_all(b"HTTP/1.0 200 OK\r\nContent-Length: 16\r\n\r\n{\"success\":true}")
            .await
            .unwrap();
    });

    let mut conn = RawHttpConn::new(target);
    let r1 = tokio::time::timeout(
        Duration::from_secs(1),
        conn.send_baked(&Bytes::from_static(b"POST / HTTP/1.1\r\n\r\n")),
    )
    .await
    .expect("204 must not block")
    .unwrap();
    assert_eq!(r1.status_code, 204);
    assert!(r1.body.is_empty());

    let r2 = conn
        .send_baked(&Bytes::from_static(b"POST / HTTP/1.1\r\n\r\n"))
        .await
        .unwrap();
    assert_eq!(r2.status_code, 200);
    assert!(r2.close_conn);
}

#[tokio::test]
async fn partial_fill_never_masked_by_circuit_trip() {
    let responses = Arc::new(Mutex::new(VecDeque::from([
        Ok(RawHttpResponse {
            status_code: 200,
            body: r#"{"success":true}"#.into(),
            close_conn: false,
        }),
        Ok(RawHttpResponse {
            status_code: 401,
            body: "".into(),
            close_conn: false,
        }),
    ])));
    let make_cand = |id: &str| TargetCandidate {
        target_id: id.into(),
        class_id: id.into(),
        endpoint: "bxxkOper".into(),
        cxxdlx: 1,
        name: id.into(),
    };
    let groups = vec![
        ("g1".into(), vec![(make_cand("c1"), Bytes::from_static(b"1"))]),
        ("g2".into(), vec![(make_cand("c2"), Bytes::from_static(b"2"))]),
    ];
    let events = Arc::new(Mutex::new(Vec::new()));
    let ev_clone = events.clone();
    let r_clone = responses.clone();
    let status = socl_engine::executor::execute_baked_groups(
        "job-partial".into(),
        groups,
        10,
        2,
        1,
        false,
        CancellationToken::new(),
        Arc::new(Semaphore::new(4)),
        Arc::new(FakeClock),
        Arc::new(tokio::sync::Mutex::new(Vec::new())),
        Arc::new(move |_| -> Box<dyn SubmitTransport> {
            Box::new(MockTransport {
                responses: r_clone.clone(),
            })
        }),
        move |evt| ev_clone.lock().unwrap().push(evt),
    )
    .await;

    assert_eq!(status, "partial");
    let circuit_count = events
        .lock()
        .unwrap()
        .iter()
        .filter(|e| matches!(e, ExecutionEvent::CircuitTripped { .. }))
        .count();
    assert_eq!(circuit_count, 1);
}

#[tokio::test]
async fn conflict_fallback_respects_opt_in_flag() {
    for (opt_in, expected_status) in [(false, "failed"), (true, "succeeded")] {
        let responses = Arc::new(Mutex::new(VecDeque::from([
            Ok(RawHttpResponse {
                status_code: 200,
                body: r#"{"success":false,"message":"与已选中课程冲突"}"#.into(),
                close_conn: false,
            }),
            Ok(RawHttpResponse {
                status_code: 200,
                body: r#"{"success":true}"#.into(),
                close_conn: false,
            }),
        ])));
        let make_cand = |id: &str| TargetCandidate {
            target_id: id.into(),
            class_id: id.into(),
            endpoint: "bxxkOper".into(),
            cxxdlx: 1,
            name: id.into(),
        };
        let groups = vec![(
            "g1".into(),
            vec![
                (make_cand("c1"), Bytes::from_static(b"1")),
                (make_cand("c2"), Bytes::from_static(b"2")),
            ],
        )];
        let r_clone = responses.clone();
        let status = socl_engine::executor::execute_baked_groups(
            format!("job-fb-{opt_in}"),
            groups,
            10,
            2,
            1,
            opt_in,
            CancellationToken::new(),
            Arc::new(Semaphore::new(4)),
            Arc::new(FakeClock),
            Arc::new(tokio::sync::Mutex::new(Vec::new())),
            Arc::new(move |_| -> Box<dyn SubmitTransport> {
                Box::new(MockTransport {
                    responses: r_clone.clone(),
                })
            }),
            |_| {},
        )
        .await;
        assert_eq!(status, expected_status);
    }
}

#[tokio::test]
async fn v3_ipc_tombstone_idempotency_cursor_and_ack_eviction() {
    let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let mock_url = format!("http://{}", listener.local_addr().unwrap());
    tokio::spawn(async move {
        while let Ok((mut sock, _)) = listener.accept().await {
            let mut buf = [0u8; 2048];
            if sock.read(&mut buf).await.unwrap_or(0) > 0 {
                let body = r#"{"success":true}"#;
                let resp = format!(
                    "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: {}\r\n\r\n{body}",
                    body.len()
                );
                let _ = sock.write_all(resp.as_bytes()).await;
            }
        }
    });

    let tmp = tempfile::tempdir().unwrap();
    let sock_path = tmp.path().join("engine.sock");
    let uds = UnixListener::bind(&sock_path).unwrap();
    let state = AppState::default();
    let app = router(state);
    tokio::spawn(async move {
        let _ = axum::serve(uds, app).await;
    });

    // 1. Cancel BEFORE execute installs tombstone
    let (code, _) = uds_request(&sock_path, "POST", "/v3/jobs/pre/cancel", None).await;
    assert_eq!(code, 200);

    let payload = serde_json::json!({
        "job_id": "pre",
        "run_id": "run-1",
        "base_url": mock_url,
        "jsessionid": "sess123",
        "batch_id": "a".repeat(32),
        "fire_at_unix_ms": now_unix_ms() - 1000,
        "groups": [{
            "group_key": "g1",
            "candidates": [{"target_id":"t1","class_id":"c1","endpoint":"bxxkOper","cxxdlx":1,"name":"Math"}]
        }]
    })
    .to_string();
    let (code, _) = uds_request(&sock_path, "POST", "/v3/jobs/execute", Some(&payload)).await;
    assert_eq!(code, 202);

    // Identical (job_id, run_id) is idempotent 200; finished run-1 can be superseded by run-2 (202).
    let (code, _) = uds_request(&sock_path, "POST", "/v3/jobs/execute", Some(&payload)).await;
    assert_eq!(code, 200);

    // Status GET returns finished/cancelled
    let (code, body) = uds_request(&sock_path, "GET", "/v3/jobs/pre", None).await;
    assert_eq!(code, 200);
    let st: JobStatusResponse = serde_json::from_str(&body).unwrap();
    assert_eq!(st.state, "finished");
    assert_eq!(st.finished_status.as_deref(), Some("cancelled"));
    assert_eq!(st.last_seq, 1);

    // Active (unfinished) job rejects a different run_id with 409 Conflict.
    let active_payload = serde_json::json!({
        "job_id": "active1",
        "run_id": "run-a",
        "base_url": mock_url,
        "jsessionid": "sess123",
        "batch_id": "a".repeat(32),
        "fire_at_unix_ms": now_unix_ms() + 60_000,
        "groups": [{
            "group_key": "g1",
            "candidates": [{"target_id":"t1","class_id":"c1","endpoint":"bxxkOper","cxxdlx":1,"name":"Math"}]
        }]
    })
    .to_string();
    let (code, _) = uds_request(&sock_path, "POST", "/v3/jobs/execute", Some(&active_payload)).await;
    assert_eq!(code, 202);
    let conflict_payload = active_payload.replace("run-a", "run-b");
    let (code, _) = uds_request(&sock_path, "POST", "/v3/jobs/execute", Some(&conflict_payload)).await;
    assert_eq!(code, 409);
    let _ = uds_request(&sock_path, "POST", "/v3/jobs/active1/cancel?run_id=run-a", None).await;

    // Ack evicts finished job
    let (code, _) = uds_request(&sock_path, "POST", "/v3/jobs/pre/ack", None).await;
    assert_eq!(code, 204);
    let (code, _) = uds_request(&sock_path, "GET", "/v3/jobs/pre", None).await;
    assert_eq!(code, 404);

    // 2. Normal execute -> SSE stream yields monotonic seq and closes after JobFinished
    let live_payload = serde_json::json!({
        "job_id": "live1",
        "run_id": "run-live",
        "base_url": mock_url,
        "jsessionid": "sess123",
        "batch_id": "b".repeat(32),
        "fire_at_unix_ms": now_unix_ms() - 1000,
        "groups": [{
            "group_key": "g1",
            "candidates": [{"target_id":"t1","class_id":"c1","endpoint":"bxxkOper","cxxdlx":1,"name":"CS"}]
        }]
    })
    .to_string();
    let (code, _) = uds_request(&sock_path, "POST", "/v3/jobs/execute", Some(&live_payload)).await;
    assert_eq!(code, 202);

    let (code, joined) = uds_request(&sock_path, "GET", "/v3/jobs/live1/events?after_seq=0", None).await;
    assert_eq!(code, 200);
    let events: Vec<SequencedEvent> = joined
        .lines()
        .filter_map(|l| l.strip_prefix("data:").map(|s| s.trim()))
        .filter(|s| !s.is_empty())
        .map(|s| serde_json::from_str::<SequencedEvent>(s).unwrap())
        .collect();
    assert!(!events.is_empty());
    for (i, ev) in events.iter().enumerate() {
        assert_eq!(ev.seq, (i + 1) as u64);
    }
    assert!(matches!(
        events.last().unwrap().event,
        ExecutionEvent::JobFinished { ref status, .. } if status == "succeeded"
    ));

    // Resume from after_seq=1 skips seq 1 cleanly
    let (code, text2) = uds_request(&sock_path, "GET", "/v3/jobs/live1/events?after_seq=1", None).await;
    assert_eq!(code, 200);
    let resumed: Vec<SequencedEvent> = text2
        .lines()
        .filter_map(|l| l.strip_prefix("data:").map(|s| s.trim()))
        .filter(|s| !s.is_empty())
        .map(|s| serde_json::from_str::<SequencedEvent>(s).unwrap())
        .collect();
    assert!(resumed.iter().all(|e| e.seq > 1));
}

#[tokio::test]
async fn v3_scoped_tombstone_and_finished_run_supersede() {
    let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let mock_url = format!("http://{}", listener.local_addr().unwrap());
    tokio::spawn(async move {
        while let Ok((mut sock, _)) = listener.accept().await {
            let mut buf = [0u8; 2048];
            if sock.read(&mut buf).await.unwrap_or(0) > 0 {
                let body = r#"{"success":true}"#;
                let resp = format!(
                    "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: {}\r\n\r\n{body}",
                    body.len()
                );
                let _ = sock.write_all(resp.as_bytes()).await;
            }
        }
    });

    let tmp = tempfile::tempdir().unwrap();
    let sock_path = tmp.path().join("engine.sock");
    let uds = UnixListener::bind(&sock_path).unwrap();
    let app = router(AppState::default());
    tokio::spawn(async move {
        let _ = axum::serve(uds, app).await;
    });

    // 1. Scoped cancel for run-1 must NOT poison run-2 of the same job_id.
    let (code, _) = uds_request(&sock_path, "POST", "/v3/jobs/sc1/cancel?run_id=run-1", None).await;
    assert_eq!(code, 200);

    let r2_payload = serde_json::json!({
        "job_id": "sc1",
        "run_id": "run-2",
        "base_url": mock_url,
        "jsessionid": "sess123",
        "batch_id": "c".repeat(32),
        "fire_at_unix_ms": now_unix_ms() - 1000,
        "groups": [{
            "group_key": "g1",
            "candidates": [{"target_id":"t1","class_id":"c1","endpoint":"bxxkOper","cxxdlx":1,"name":"OS"}]
        }]
    })
    .to_string();
    let (code, _) = uds_request(&sock_path, "POST", "/v3/jobs/execute", Some(&r2_payload)).await;
    assert_eq!(code, 202);

    let (_, joined) = uds_request(&sock_path, "GET", "/v3/jobs/sc1/events?after_seq=0", None).await;
    assert!(joined.contains("\"succeeded\""), "run-2 should succeed despite run-1 tombstone: {joined}");

    // 2. Un-acked finished run-2 must be cleanly superseded by run-3 (no 409).
    let r3_payload = r2_payload.replace("run-2", "run-3");
    let (code, _) = uds_request(&sock_path, "POST", "/v3/jobs/execute", Some(&r3_payload)).await;
    assert_eq!(code, 202);

    let (code, body) = uds_request(&sock_path, "GET", "/v3/jobs/sc1", None).await;
    assert_eq!(code, 200);
    let st: JobStatusResponse = serde_json::from_str(&body).unwrap();
    assert_eq!(st.run_id, "run-3");
}
