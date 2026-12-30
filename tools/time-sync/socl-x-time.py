"""Slew only when NTP is unavailable and independent TLS clocks agree."""
import concurrent.futures
import ctypes
import email.utils
import http.client
import os
import statistics
import sys
import time

SOURCES = ("www.baidu.com", "www.qq.com", "www.aliyun.com", "www.cloudflare.com")


def sample(host):
    conn = http.client.HTTPSConnection(host, timeout=3)
    try:
        conn.connect()
        start = time.time()
        tick = time.monotonic()
        conn.request("HEAD", "/", headers={"Cache-Control": "no-cache"})
        response = conn.getresponse()
        end = time.time()
        elapsed = time.monotonic() - tick
        if not 200 <= response.status < 400 or response.getheader("Age", "0") != "0":
            return None
        if elapsed > 0.8 or abs(end - start - elapsed) > 0.02:
            return None
        date = email.utils.parsedate_to_datetime(response.getheader("Date"))
        if date.tzinfo is None:
            return None
        return date.timestamp() + 0.5 - (start + end) / 2
    except (OSError, ValueError, TypeError, http.client.HTTPException):
        return None
    finally:
        conn.close()


def consensus(samples):
    values = [v for v in samples if v is not None]
    if len(values) < 3:
        return None
    mid = statistics.median(values)
    good = [v for v in values if abs(v - mid) <= 0.8]
    if len(good) < 3 or max(good) - min(good) > 1.25:
        return None
    return statistics.median(good)


def unsynced():
    # modes=0 reads Linux discipline status. TIME_ERROR (5) includes
    # STA_UNSYNC. Also defer to timesyncd's successful synchronization marker.
    state = ctypes.create_string_buffer(512)
    status = ctypes.CDLL(None).adjtimex(ctypes.byref(state))
    return status == 5 and not os.path.exists("/run/systemd/timesync/synchronized")


class Timeval(ctypes.Structure):
    _fields_ = [("sec", ctypes.c_long), ("usec", ctypes.c_long)]


def to_timeval(offset):
    # Normalize microseconds so rounding never yields ±1_000_000 (EINVAL on Linux).
    total_us = round(offset * 1_000_000)
    sec, rem = divmod(abs(total_us), 1_000_000)
    if total_us < 0:
        return Timeval(-sec, -rem)
    return Timeval(sec, rem)


def main():
    if not unsynced():
        print("NTP synchronized, fallback idle")
        return
    with concurrent.futures.ThreadPoolExecutor(4) as workers:
        results = list(workers.map(sample, SOURCES))
    offset = consensus(results)
    if offset is None or abs(offset) > 60:
        raise SystemExit("No reliable TLS clock consensus within 60 seconds")
    print(f"TLS consensus {offset:+.3f}s, valid sources {sum(v is not None for v in results)}")
    libc = ctypes.CDLL(None, use_errno=True)
    adjtime = libc.adjtime
    adjtime.argtypes = [ctypes.POINTER(Timeval), ctypes.POINTER(Timeval)]
    adjtime.restype = ctypes.c_int
    pending = Timeval()
    if adjtime(None, ctypes.byref(pending)) != 0:
        raise OSError(ctypes.get_errno(), os.strerror(ctypes.get_errno()))
    left = pending.sec + pending.usec / 1e6
    print(f"Pending slew {left:+.3f}s")
    if sys.argv[1:] != ["--apply"] or abs(offset) < 1.5 or abs(left) > 0.5 or not unsynced():
        return
    # adjtime slews gradually. Never step CLOCK_REALTIME or mark NTP synced.
    adjust = to_timeval(offset)
    if adjtime(ctypes.byref(adjust), None) != 0:
        raise OSError(ctypes.get_errno(), os.strerror(ctypes.get_errno()))
    print("Gradual correction queued")


if __name__ == "__main__":
    main()
