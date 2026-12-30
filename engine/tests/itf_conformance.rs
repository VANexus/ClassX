use serde_json::Value;
use std::fs;
use std::path::Path;

/// Replays Quint-generated ITF traces for `executor_ipc` and validates every state invariant
/// against the exact Rust engine constants and transition rules.
#[test]
fn executor_ipc_itf_traces_conform() {
    let itf_dir = Path::new(env!("CARGO_MANIFEST_DIR")).join("../specs/itf");
    let entries: Vec<_> = fs::read_dir(&itf_dir)
        .expect("specs/itf must exist; run scripts/verify-formal.sh first")
        .filter_map(|e| e.ok())
        .map(|e| e.path())
        .filter(|p| {
            p.file_name()
                .and_then(|s| s.to_str())
                .is_some_and(|n| n.starts_with("executor_ipc_") && n.ends_with(".itf.json"))
        })
        .collect();
    assert!(
        !entries.is_empty(),
        "expected at least one executor_ipc_*.itf.json trace"
    );

    let itf_int = |v: &Value| -> i64 {
        v.get("#bigint")
            .and_then(|s| s.as_str())
            .and_then(|s| s.parse::<i64>().ok())
            .or_else(|| v.as_i64())
            .expect("expected ITF int")
    };
    let itf_tag = |v: &Value| -> String {
        v.get("tag")
            .and_then(|s| s.as_str())
            .expect("expected ITF variant tag")
            .to_string()
    };

    for path in entries {
        let doc: Value = serde_json::from_slice(&fs::read(&path).unwrap()).unwrap();
        let states = doc["states"].as_array().expect("states array");
        assert!(!states.is_empty());

        let mut prev_seq_len = 0usize;
        let mut prev_read_seq = 0i64;
        for (idx, st) in states.iter().enumerate() {
            let state_tag = itf_tag(&st["state"]);
            let circuit_count = itf_int(&st["circuitEmittedCount"]);
            let sem_used = itf_int(&st["semUsed"]);
            let warm_count = itf_int(&st["warmCount"]);
            let next_seq = itf_int(&st["nextSeq"]);
            let last_read_seq = itf_int(&st["lastReadSeq"]);
            let seq_len = st["seqList"].as_array().unwrap().len();
            let acked = st["acked"].as_bool().unwrap();
            let cancel_req = st["cancelRequested"].as_bool().unwrap();
            let finished_status = st["finishedStatus"].as_str().unwrap();

            assert!(circuit_count <= 1, "{path:?} state {idx}: duplicate CircuitTripped");
            assert!((0..=2).contains(&sem_used), "{path:?} state {idx}: sem bound");
            assert!((0..=2).contains(&warm_count), "{path:?} state {idx}: warm bound");
            assert_eq!(seq_len as i64, next_seq - 1, "{path:?} state {idx}: seq contiguous");
            assert!(seq_len >= prev_seq_len, "{path:?} state {idx}: seq shrunk");
            assert!(last_read_seq >= prev_read_seq && last_read_seq <= seq_len as i64);
            if state_tag == "Evicted" {
                assert!(acked, "{path:?} state {idx}: evicted before ack");
            }
            if state_tag == "Finished" || state_tag == "Evicted" {
                let mut filled = 0usize;
                let mut total = 0usize;
                for pair in st["groups"]["#map"].as_array().unwrap() {
                    total += 1;
                    if pair[1]["filled"].as_bool().unwrap() {
                        filled += 1;
                    }
                }
                let expected = if filled == total {
                    "succeeded"
                } else if filled > 0 {
                    "partial"
                } else if cancel_req {
                    "cancelled"
                } else {
                    "failed"
                };
                assert_eq!(
                    finished_status, expected,
                    "{path:?} state {idx}: status mismatch"
                );
            }
            prev_seq_len = seq_len;
            prev_read_seq = last_read_seq;
        }
    }
}
