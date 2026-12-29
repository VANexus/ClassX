use socl_engine::{
    clock,
    executor::classify_response,
    pool::{RawHttpConn, bake_request, parse_http_target},
    types::Outcome::*,
};
use std::time::Duration;
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::TcpListener;

#[test]
fn form_is_exact_and_headers_cannot_be_injected() {
    let t = parse_http_target("http://localhost:9090/jsxsd/").unwrap();
    let batch = "b".repeat(32);
    let session = std::process::id().to_string();
    for endpoint in [
        "xxxkOper",
        "ggxxkxkOper",
        "bxxkOper",
        "bxqjhxkOper",
        "knjxkOper",
    ] {
        let frame = bake_request(&t, endpoint, "a&b=1 +", &session, &batch, 2).unwrap();
        let (headers, body) = std::str::from_utf8(&frame)
            .unwrap()
            .split_once("\r\n\r\n")
            .unwrap();
        assert_eq!(
            headers.lines().next().unwrap(),
            format!("POST /jsxsd/xsxkkc/{endpoint} HTTP/1.1")
        );
        assert_eq!(body, "jx0404id=a%26b%3D1+%2B&xkzy=&trjf=&cxxdlx=2");
        for field in [
            "Content-Type: application/x-www-form-urlencoded; charset=UTF-8",
            "X-Requested-With: XMLHttpRequest",
            "Origin: http://localhost:9090",
            &format!("Content-Length: {}", body.len()),
            &format!("Referer: http://localhost:9090/jsxsd/xsxk/xsxk_index?jx0502zbid={batch}"),
        ] {
            assert!(headers.lines().any(|h| h == field));
        }
    }
    assert!(bake_request(&t, "xxxkOper", "c", "\r\n", &batch, 1).is_err());
    assert!(bake_request(&t, "xstkOper", "c", &session, &batch, 1).is_err());
    assert!(bake_request(&t, "xxxkOper", "c", &session, "", 1).is_err());
    assert!(parse_http_target("https://localhost/jsxsd").is_err());
}

#[test]
fn classification_is_strict_and_does_not_echo_upstream_data() {
    for (status, body, expected) in [
        (200, r#"{"success":true}"#, Filled),
        (500, r#"{"success":true}"#, Busy),
        (302, "", AuthExpired),
        (401, "", AuthExpired),
        (429, "", RateLimited),
        (403, "", RateLimited),
        (200, "<html>已选课程</html>", InvalidResponse),
        (200, "<form action='LoginToXkLdap'>", AuthExpired),
        (200, r#"{"success":"true"}"#, ConflictOrError),
        (200, r#"{"success":false,"message":"已选人数已满"}"#, Full),
        (200, r#"{"success":false,"msg":"余量不足"}"#, Full),
        (
            200,
            r#"{"success":false,"message":"与已选中课程冲突"}"#,
            Conflict,
        ),
        (
            200,
            r#"{"success":false,"message":"学分已满"}"#,
            CreditLimit,
        ),
        (
            200,
            r#"{"success":false,"message":"该课程已选，不能重复选"}"#,
            Duplicate,
        ),
        (200, r#"{"success":false,"message":"成绩已经及格"}"#, Passed),
        (
            200,
            r#"{"success":false,"message":"当前非公共选修课！"}"#,
            NotEligible,
        ),
        (200, r#"{"success":false,"message":"系统繁忙"}"#, Busy),
        (
            200,
            r#"{"success":false,"message":"当前未开放选课"}"#,
            NotOpenYet,
        ),
        (200, r#"{"success":false,"message":"选课已结束"}"#, Closed),
        (
            200,
            r#"{"success":false,"message":"已选人数 3"}"#,
            ConflictOrError,
        ),
        (
            200,
            r#"{"success":false,"message":"PRIVATE_MARKER"}"#,
            ConflictOrError,
        ),
        (200, "[true]", InvalidResponse),
    ] {
        let (success, kind, msg) = classify_response(status, body);
        assert_eq!(kind, expected);
        assert_eq!(success, expected == Filled);
        assert!(!msg.contains("PRIVATE_MARKER"));
    }
}

#[tokio::test]
async fn lost_post_response_never_replays() {
    let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let target = parse_http_target(&format!("http://{}", listener.local_addr().unwrap())).unwrap();
    let server = tokio::spawn(async move {
        let (mut c, _) = listener.accept().await.unwrap();
        let mut buf = [0; 2048];
        c.read_exact(&mut buf[..4]).await.unwrap();
        drop(c);
        assert!(
            tokio::time::timeout(Duration::from_millis(200), listener.accept())
                .await
                .is_err()
        );
    });
    let mut conn = RawHttpConn::new(target);
    assert!(
        conn.send_baked(&bytes::Bytes::from_static(b"POST / HTTP/1.1\r\n\r\n"))
            .await
            .is_err()
    );
    server.await.unwrap();
}

async fn probe(offset: Option<i64>, frozen: bool) -> Result<f64, clock::ClockError> {
    let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let url = format!("http://{}", listener.local_addr().unwrap());
    let start = chrono::Utc::now();
    tokio::spawn(async move {
        let (mut c, _) = listener.accept().await.unwrap();
        let mut buf = [0; 2048];
        while let Ok(n) = c.read(&mut buf).await {
            if n == 0 {
                break;
            }
            let now = if frozen { start } else { chrono::Utc::now() };
            let date = offset
                .map(|ms| {
                    format!(
                        "Date: {}\r\n",
                        (now + chrono::Duration::milliseconds(ms)).format("%a, %d %b %Y %T GMT")
                    )
                })
                .unwrap_or_default();
            if c.write_all(format!("HTTP/1.1 200 OK\r\n{date}Content-Length: 0\r\n\r\n").as_bytes())
                .await
                .is_err()
            {
                break;
            }
        }
    });
    clock::calibrate(&url, 6).await.map(|v| v.server_offset_ms)
}

#[tokio::test]
async fn date_edges_and_unusable_clocks() {
    let (ahead, behind, missing, frozen, extreme) = tokio::join!(
        probe(Some(750), false),
        probe(Some(-850), false),
        probe(None, false),
        probe(Some(0), true),
        probe(Some(60000), false)
    );
    assert!((ahead.unwrap() - 750.0).abs() < 100.0);
    assert!((behind.unwrap() + 850.0).abs() < 100.0);
    assert!(missing.is_err() && frozen.is_err() && extreme.is_err());
}

#[tokio::test]
async fn large_stable_campus_skew_needs_two_edges() {
    let skew = probe(Some(-22000), false).await.unwrap();
    assert!((skew + 22000.0).abs() < 100.0);
}
