use crate::pool::parse_http_target;
use crate::types::{CalibrationResult, now_unix_ms};
use chrono::DateTime;
use std::future::Future;
use std::pin::Pin;
use std::time::{Duration, Instant};
use thiserror::Error;
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::TcpStream;

pub trait Clock: Send + Sync {
    fn now_unix_ms(&self) -> i64;
    fn monotonic_now(&self) -> Instant;
    fn sleep(&self, dur: Duration) -> Pin<Box<dyn Future<Output = ()> + Send + '_>>;
}

#[derive(Debug, Default, Clone, Copy)]
pub struct SystemClock;

impl Clock for SystemClock {
    fn now_unix_ms(&self) -> i64 {
        now_unix_ms()
    }
    fn monotonic_now(&self) -> Instant {
        Instant::now()
    }
    fn sleep(&self, dur: Duration) -> Pin<Box<dyn Future<Output = ()> + Send + '_>> {
        Box::pin(tokio::time::sleep(dur))
    }
}

#[derive(Debug, Error)]
pub enum ClockError {
    #[error("invalid target url: {0}")]
    InvalidUrl(String),
    #[error("io error: {0}")]
    Io(#[from] std::io::Error),
    #[error("未观察到可靠的教务 HTTP Date 跳秒，请稍后重试")]
    NoSamples,
    #[error("教务与主机时差超过 30 秒，请检查主机 NTP 同步状态")]
    ExcessiveSkew,
    #[error("教务时差较大且未通过连续两次跳秒校验，请检查主机 NTP 同步状态")]
    UnstableSkew,
}

pub async fn calibrate(target_url: &str, samples: usize) -> Result<CalibrationResult, ClockError> {
    let parsed = parse_http_target(target_url).map_err(ClockError::InvalidUrl)?;
    // At 50 ms spacing, shorter runs need not observe even one Date edge.
    let n = samples.clamp(22, 32);

    let mut stream = TcpStream::connect((parsed.host.as_str(), parsed.port)).await?;
    let _ = stream.set_nodelay(true);

    let path = if parsed.base_path.is_empty() {
        "/".to_string()
    } else {
        format!("{}/", parsed.base_path)
    };
    let req = format!(
        "HEAD {path} HTTP/1.1\r\nHost: {}\r\nUser-Agent: socl-engine/0.2\r\nConnection: keep-alive\r\n\r\n",
        parsed.host_header
    );

    let mut rtts_us = Vec::with_capacity(n);
    let mut edge_offsets_ms = Vec::new();
    let mut prev_sample: Option<(i64, f64)> = None;
    let mut buf = vec![0u8; 4096];

    // A larger correction needs two consistent, consecutive second boundaries.
    let mut verify_skew = false;
    for i in 0..n + 22 {
        let mut attempt_ok = false;
        for _retry in 0..2 {
            let t0_wall = chrono::Utc::now().timestamp_micros() as f64 / 1000.0;
            let t0 = Instant::now();
            if stream.write_all(req.as_bytes()).await.is_err() {
                stream = TcpStream::connect((parsed.host.as_str(), parsed.port)).await?;
                let _ = stream.set_nodelay(true);
                stream.write_all(req.as_bytes()).await?;
                prev_sample = None;
            }

            let mut total = 0usize;
            let mut closed_early = false;
            let mut header_end = 0usize;
            loop {
                let read_n =
                    tokio::time::timeout(Duration::from_secs(3), stream.read(&mut buf[total..]))
                        .await
                        .map_err(|_| {
                            std::io::Error::new(std::io::ErrorKind::TimedOut, "clock probe timeout")
                        })??;
                if read_n == 0 {
                    closed_early = true;
                    break;
                }
                total += read_n;
                if let Some(pos) = find_header_end(&buf[..total]) {
                    header_end = pos;
                    break;
                }
                if total == buf.len() {
                    closed_early = true;
                    break;
                }
            }
            if closed_early {
                stream = TcpStream::connect((parsed.host.as_str(), parsed.port)).await?;
                let _ = stream.set_nodelay(true);
                prev_sample = None;
                continue;
            }

            let rtt = t0.elapsed();
            let t1_wall = chrono::Utc::now().timestamp_micros() as f64 / 1000.0;
            let rtt_us = rtt.as_micros() as u64;

            let headers = String::from_utf8_lossy(&buf[..header_end]);
            let status = headers.split_ascii_whitespace().nth(1);
            let unexpected_trailing = total > header_end;
            if matches!(
                status,
                Some("200" | "204" | "301" | "302" | "303" | "307" | "308")
            ) && extract_header(&headers, "age").is_none_or(|age| age == "0")
                && let Some(date_str) = extract_header(&headers, "date")
                && let Ok(dt) = DateTime::parse_from_rfc2822(date_str)
                && rtt_us <= 250_000
                && (t1_wall - t0_wall - rtt_us as f64 / 1000.0).abs() < 10.0
            {
                let server_sec = dt.timestamp();
                let local_mid_ms = (t0_wall + t1_wall) / 2.0;
                rtts_us.push(rtt_us);
                if let Some((prev_sec, prev_mid)) = prev_sample {
                    if server_sec < prev_sec {
                        return Err(ClockError::NoSamples);
                    }
                    if server_sec > prev_sec + 1 {
                        // A pause or backend node hop skipped a second boundary; reset pairing.
                        prev_sample = Some((server_sec, local_mid_ms));
                    } else if server_sec == prev_sec + 1
                        && (0.0..=200.0).contains(&(local_mid_ms - prev_mid))
                    {
                        let offset = server_sec as f64 * 1000.0 - (prev_mid + local_mid_ms) / 2.0;
                        if offset.abs() > 30_000.0 {
                            return Err(ClockError::ExcessiveSkew);
                        }
                        verify_skew |= offset.abs() > 5_000.0;
                        edge_offsets_ms.push(offset);
                        prev_sample = Some((server_sec, local_mid_ms));
                    } else {
                        prev_sample = Some((server_sec, local_mid_ms));
                    }
                } else {
                    prev_sample = Some((server_sec, local_mid_ms));
                }
            } else {
                prev_sample = None;
            }
            let conn_close = extract_header(&headers, "connection")
                .is_some_and(|c| c.eq_ignore_ascii_case("close"));
            if (conn_close || unexpected_trailing) && (i + 1 < n || verify_skew) {
                stream = TcpStream::connect((parsed.host.as_str(), parsed.port)).await?;
                let _ = stream.set_nodelay(true);
                prev_sample = None;
            }
            attempt_ok = true;
            break;
        }
        if !attempt_ok {
            continue;
        }

        if i + 1 >= n && (!verify_skew || edge_offsets_ms.len() >= 2) {
            break;
        }
        tokio::time::sleep(Duration::from_millis(50)).await;
    }

    if edge_offsets_ms.is_empty() {
        return Err(ClockError::NoSamples);
    }

    rtts_us.sort_unstable();
    let p50 = rtts_us[rtts_us.len() / 2];
    let p99_idx = ((rtts_us.len() as f64) * 0.99).ceil() as usize;
    let p99 = rtts_us[p99_idx.saturating_sub(1).min(rtts_us.len() - 1)];
    let jitter = rtts_us[rtts_us.len() - 1].saturating_sub(rtts_us[0]);

    edge_offsets_ms.sort_by(|a, b| a.total_cmp(b));
    if verify_skew
        && (edge_offsets_ms.len() < 2
            || edge_offsets_ms[edge_offsets_ms.len() - 1] - edge_offsets_ms[0] > 100.0)
    {
        return Err(ClockError::UnstableSkew);
    }
    let server_offset_ms = edge_offsets_ms[edge_offsets_ms.len() / 2];

    Ok(CalibrationResult {
        server_offset_ms,
        rtt_p50_us: p50,
        rtt_p99_us: p99,
        jitter_us: jitter,
        samples: rtts_us.len(),
    })
}

fn find_header_end(buf: &[u8]) -> Option<usize> {
    buf.windows(4).position(|w| w == b"\r\n\r\n").map(|p| p + 4)
}

fn extract_header<'a>(headers: &'a str, name: &str) -> Option<&'a str> {
    for line in headers.lines().skip(1) {
        if let Some((k, v)) = line.split_once(':')
            && k.trim().eq_ignore_ascii_case(name)
        {
            return Some(v.trim());
        }
    }
    None
}
