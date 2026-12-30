use bytes::Bytes;
use socket2::{SockRef, TcpKeepalive};
use std::future::Future;
use std::pin::Pin;
use std::time::Duration;
use thiserror::Error;
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::TcpStream;
use url::Url;

#[derive(Debug, Clone)]
pub struct HttpTarget {
    pub host: String,
    pub port: u16,
    pub host_header: String,
    pub base_path: String,
}

pub fn parse_http_target(raw: &str) -> Result<HttpTarget, String> {
    let url = Url::parse(raw).map_err(|e| e.to_string())?;
    if url.scheme() != "http" || !url.username().is_empty() || url.password().is_some() {
        return Err("expected an HTTP base URL without userinfo".into());
    }
    let host = url
        .host_str()
        .ok_or_else(|| "missing host".to_string())?
        .to_string();
    let port = url.port_or_known_default().unwrap_or(80);
    let host_header = if port == 80 {
        host.clone()
    } else {
        format!("{host}:{port}")
    };
    let base_path = url.path().trim_end_matches('/').to_string();
    Ok(HttpTarget {
        host,
        port,
        host_header,
        base_path,
    })
}

pub fn bake_request(
    target: &HttpTarget,
    endpoint: &str,
    class_id: &str,
    jsessionid: &str,
    batch_id: &str,
    cxxdlx: u8,
) -> Result<Bytes, &'static str> {
    if !matches!(
        endpoint,
        "xxxkOper" | "ggxxkxkOper" | "bxqjhxkOper" | "knjxkOper" | "bxxkOper"
    ) || class_id.trim().is_empty()
        || !matches!(cxxdlx, 1 | 2)
        || batch_id.len() != 32
        || !batch_id.bytes().all(|c| c.is_ascii_hexdigit())
        || jsessionid.is_empty()
        || !jsessionid
            .bytes()
            .all(|c| c.is_ascii_graphic() && !b";,\x22\\".contains(&c))
    {
        return Err("invalid submission parameters");
    }
    let path = format!("{}/xsxkkc/{endpoint}", target.base_path);
    let origin = format!("http://{}", target.host_header);
    let referer = format!(
        "{origin}{}/xsxk/xsxk_index?jx0502zbid={batch_id}",
        target.base_path
    );
    let body = url::form_urlencoded::Serializer::new(String::new())
        .append_pair("jx0404id", class_id)
        .append_pair("xkzy", "")
        .append_pair("trjf", "")
        .append_pair("cxxdlx", if cxxdlx == 2 { "2" } else { "1" })
        .finish();
    Ok(Bytes::from(format!(
        "POST {path} HTTP/1.1\r\n\
         Host: {}\r\n\
         Cookie: JSESSIONID={jsessionid}\r\n\
         Origin: {origin}\r\n\
         Referer: {referer}\r\n\
         User-Agent: Mozilla/5.0\r\n\
         X-Requested-With: XMLHttpRequest\r\n\
         Content-Type: application/x-www-form-urlencoded; charset=UTF-8\r\n\
         Content-Length: {}\r\n\
         Accept: */*\r\n\
         Accept-Encoding: identity\r\n\
         Connection: keep-alive\r\n\r\n{body}",
        target.host_header,
        body.len()
    )))
}

#[derive(Debug, Clone)]
pub struct RawHttpResponse {
    pub status_code: u16,
    pub body: String,
    pub close_conn: bool,
}

#[derive(Debug, Error)]
pub enum PoolError {
    #[error("io error: {0}")]
    Io(#[from] std::io::Error),
    #[error("invalid http response: {0}")]
    Protocol(String),
    #[error("timeout")]
    Timeout,
}

/// Transport seam for submitting baked HTTP POST frames (real TCP or deterministic mock).
pub trait SubmitTransport: Send {
    fn warm_up(&mut self) -> Pin<Box<dyn Future<Output = Result<(), PoolError>> + Send + '_>>;
    fn send_baked(
        &mut self,
        frame: &Bytes,
    ) -> Pin<Box<dyn Future<Output = Result<RawHttpResponse, PoolError>> + Send + '_>>;
}

pub struct RawHttpConn {
    target: HttpTarget,
    stream: Option<TcpStream>,
    read_buf: Vec<u8>,
}

impl SubmitTransport for RawHttpConn {
    fn warm_up(&mut self) -> Pin<Box<dyn Future<Output = Result<(), PoolError>> + Send + '_>> {
        Box::pin(RawHttpConn::warm_up(self))
    }
    fn send_baked(
        &mut self,
        frame: &Bytes,
    ) -> Pin<Box<dyn Future<Output = Result<RawHttpResponse, PoolError>> + Send + '_>> {
        let frame = frame.clone();
        Box::pin(async move { RawHttpConn::send_baked(self, &frame).await })
    }
}

impl RawHttpConn {
    pub fn new(target: HttpTarget) -> Self {
        Self {
            target,
            stream: None,
            read_buf: Vec::with_capacity(8192),
        }
    }

    pub async fn warm_up(&mut self) -> Result<(), PoolError> {
        if let Some(stream) = self.stream.as_ref() {
            // Only reconnect before writing a new frame, never after a write.
            if matches!(stream.try_read(&mut [0u8; 1]), Err(e) if e.kind() == std::io::ErrorKind::WouldBlock)
            {
                return Ok(());
            }
            self.stream = None;
        }
        let stream = TcpStream::connect((self.target.host.as_str(), self.target.port)).await?;
        let _ = stream.set_nodelay(true);
        let sock_ref = SockRef::from(&stream);
        let ka = TcpKeepalive::new()
            .with_time(Duration::from_secs(30))
            .with_interval(Duration::from_secs(10));
        let _ = sock_ref.set_tcp_keepalive(&ka);
        self.stream = Some(stream);
        Ok(())
    }

    pub async fn send_baked(&mut self, frame: &Bytes) -> Result<RawHttpResponse, PoolError> {
        // A lost response does not mean the server did not commit the POST.
        let result = tokio::time::timeout(Duration::from_secs(10), self.send_once(frame))
            .await
            .unwrap_or(Err(PoolError::Timeout));
        if !matches!(&result, Ok(resp) if !resp.close_conn) {
            self.stream = None;
            self.read_buf.clear();
        }
        result
    }

    async fn send_once(&mut self, frame: &Bytes) -> Result<RawHttpResponse, PoolError> {
        self.warm_up().await?;
        let stream = self.stream.as_mut().unwrap();
        stream.write_all(frame).await?;

        self.read_buf.clear();
        let mut tmp = [0u8; 4096];
        let header_end = loop {
            let n = tokio::time::timeout(Duration::from_secs(6), stream.read(&mut tmp))
                .await
                .map_err(|_| PoolError::Timeout)??;
            if n == 0 {
                return Err(PoolError::Io(std::io::Error::new(
                    std::io::ErrorKind::UnexpectedEof,
                    "eof before headers",
                )));
            }
            self.read_buf.extend_from_slice(&tmp[..n]);
            if let Some(pos) = self
                .read_buf
                .windows(4)
                .position(|w| w == b"\r\n\r\n")
                .map(|p| p + 4)
            {
                break pos;
            }
            if self.read_buf.len() > 64 * 1024 {
                return Err(PoolError::Protocol("headers too large".into()));
            }
        };

        let header_str = String::from_utf8_lossy(&self.read_buf[..header_end]).into_owned();
        let (http_ver, status_code) = parse_status_line(&header_str)?;
        let mut content_length: Option<usize> = None;
        let mut is_chunked = false;
        let mut close_conn = http_ver == "HTTP/1.0";

        for line in header_str.lines().skip(1) {
            if let Some((k, v)) = line.split_once(':') {
                let k = k.trim().to_ascii_lowercase();
                let v = v.trim();
                match k.as_str() {
                    "content-length" => {
                        let parsed_len: usize = v
                            .parse()
                            .map_err(|_| PoolError::Protocol("bad length".into()))?;
                        if let Some(prev) = content_length
                            && prev != parsed_len
                        {
                            return Err(PoolError::Protocol("conflicting content-length".into()));
                        }
                        if content_length.is_some() {
                            return Err(PoolError::Protocol("duplicate length".into()));
                        }
                        content_length = Some(parsed_len);
                    }
                    "transfer-encoding" if v.to_ascii_lowercase().contains("chunked") => {
                        is_chunked = true;
                    }
                    "connection" if v.eq_ignore_ascii_case("close") => close_conn = true,
                    "connection" if v.eq_ignore_ascii_case("keep-alive") && http_ver == "HTTP/1.0" => {
                        close_conn = false;
                    }
                    _ => {}
                }
            }
        }

        if is_chunked && content_length.is_some() {
            return Err(PoolError::Protocol("ambiguous framing".into()));
        }

        // RFC 9112: 1xx, 204, and 304 responses MUST NOT carry a body.
        if (100..200).contains(&status_code) || status_code == 204 || status_code == 304 {
            return Ok(RawHttpResponse {
                status_code,
                body: String::new(),
                close_conn,
            });
        }

        let body_bytes = if let Some(len) = content_length {
            if len > 1 << 20 {
                return Err(PoolError::Protocol("response too large".into()));
            }
            while self.read_buf.len() < header_end + len {
                let n = tokio::time::timeout(Duration::from_secs(6), stream.read(&mut tmp))
                    .await
                    .map_err(|_| PoolError::Timeout)??;
                if n == 0 {
                    return Err(PoolError::Protocol("truncated body".into()));
                }
                self.read_buf.extend_from_slice(&tmp[..n]);
            }
            let end = (header_end + len).min(self.read_buf.len());
            self.read_buf[header_end..end].to_vec()
        } else if is_chunked {
            let mut decoder = ChunkDecoder::new();
            let mut cursor = header_end;
            loop {
                if self.read_buf.len() - header_end > 1 << 20 {
                    return Err(PoolError::Protocol("response too large".into()));
                }
                if let Some(body) = decoder.feed(&self.read_buf, &mut cursor)? {
                    break body;
                }
                let n = tokio::time::timeout(Duration::from_secs(6), stream.read(&mut tmp))
                    .await
                    .map_err(|_| PoolError::Timeout)??;
                if n == 0 {
                    return Err(PoolError::Protocol("truncated chunks".into()));
                }
                self.read_buf.extend_from_slice(&tmp[..n]);
            }
        } else {
            // Read until EOF with explicit per-read timeout.
            close_conn = true;
            loop {
                if self.read_buf.len() - header_end > 1 << 20 {
                    return Err(PoolError::Protocol("response too large".into()));
                }
                let n = tokio::time::timeout(Duration::from_secs(6), stream.read(&mut tmp))
                    .await
                    .map_err(|_| PoolError::Timeout)??;
                if n == 0 {
                    break self.read_buf[header_end..].to_vec();
                }
                self.read_buf.extend_from_slice(&tmp[..n]);
            }
        };

        Ok(RawHttpResponse {
            status_code,
            body: String::from_utf8_lossy(&body_bytes).into_owned(),
            close_conn,
        })
    }
}

fn parse_status_line(headers: &str) -> Result<(String, u16), PoolError> {
    let first = headers
        .lines()
        .next()
        .ok_or_else(|| PoolError::Protocol("empty status line".into()))?;
    let mut parts = first.split_whitespace();
    let ver = parts
        .next()
        .ok_or_else(|| PoolError::Protocol("missing http version".into()))?;
    let code = parts
        .next()
        .ok_or_else(|| PoolError::Protocol("missing status code".into()))?;
    let status = code
        .parse()
        .map_err(|_| PoolError::Protocol(format!("bad status code: {code}")))?;
    Ok((ver.to_string(), status))
}

/// Incremental O(N) chunked transfer decoder.
struct ChunkDecoder {
    out: Vec<u8>,
    expect_size: Option<usize>,
    done_zero: bool,
}

impl ChunkDecoder {
    fn new() -> Self {
        Self {
            out: Vec::new(),
            expect_size: None,
            done_zero: false,
        }
    }

    fn feed(&mut self, buf: &[u8], cursor: &mut usize) -> Result<Option<Vec<u8>>, PoolError> {
        loop {
            let data = &buf[*cursor..];
            if self.done_zero {
                if data.starts_with(b"\r\n") {
                    *cursor += 2;
                    return Ok(Some(std::mem::take(&mut self.out)));
                }
                if let Some(pos) = data.windows(4).position(|w| w == b"\r\n\r\n") {
                    *cursor += pos + 4;
                    return Ok(Some(std::mem::take(&mut self.out)));
                }
                return Ok(None);
            }
            if let Some(len) = self.expect_size {
                if data.len() < len + 2 {
                    return Ok(None);
                }
                if &data[len..len + 2] != b"\r\n" {
                    return Err(PoolError::Protocol("bad chunk terminator".into()));
                }
                self.out.extend_from_slice(&data[..len]);
                *cursor += len + 2;
                self.expect_size = None;
                continue;
            }
            let Some(end) = data.windows(2).position(|w| w == b"\r\n") else {
                return Ok(None);
            };
            let line = String::from_utf8_lossy(&data[..end]);
            let len = usize::from_str_radix(line.split(';').next().unwrap_or("").trim(), 16)
                .map_err(|_| PoolError::Protocol("bad chunk size".into()))?;
            if len > 1 << 20 {
                return Err(PoolError::Protocol("chunk too large".into()));
            }
            *cursor += end + 2;
            if len == 0 {
                self.done_zero = true;
            } else {
                self.expect_size = Some(len);
            }
        }
    }
}

#[cfg(test)]
pub(crate) fn decode_chunked_for_test(data: &[u8]) -> Result<Option<Vec<u8>>, PoolError> {
    let mut dec = ChunkDecoder::new();
    let mut cur = 0;
    dec.feed(data, &mut cur)
}

#[test]
fn incomplete_chunks_cannot_confirm_success() {
    let partial = b"10\r\n{\"success\":true}\r\n";
    assert!(decode_chunked_for_test(partial).unwrap().is_none());
    assert!(decode_chunked_for_test(b"xyz\r\n").is_err());
    let mut complete = partial.to_vec();
    complete.extend_from_slice(b"0\r\n\r\n");
    assert_eq!(
        decode_chunked_for_test(&complete).unwrap().unwrap(),
        br#"{"success":true}"#
    );
}
