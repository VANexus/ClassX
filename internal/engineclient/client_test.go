package engineclient

import (
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestClockOriginAndExpiry(t *testing.T) {
	c := New("")
	c.clockTarget = "http://localhost/jsxsd"
	c.clockAt = time.Now()
	c.clock = CalibrationResult{Samples: 22, ServerOffsetMs: -125.5}
	if got := c.ClockOffset(c.clockTarget); got != -125500*time.Microsecond {
		t.Fatalf("wrong offset %v", got)
	}
	if c.ClockOffset("http://localhost/other") != 0 {
		t.Fatal("reused a measurement for a different origin or path")
	}
	c.clockAt = time.Now().Add(-31 * time.Second)
	if c.ClockOffset(c.clockTarget) != 0 {
		t.Fatal("reused expired measurement")
	}
}

func TestFreshClockRetryAndFailure(t *testing.T) {
	for _, recover := range []bool{true, false} {
		var hits atomic.Int32
		c := New("")
		c.http = &http.Client{Transport: clockTransport(func(req *http.Request) (*http.Response, error) {
			if req.URL.Path != "/calibrate" {
				t.Error("unexpected job submitted")
			}
			n := hits.Add(1)
			status, body := 502, "unavailable"
			if n == 2 {
				status, body = 200, `{"samples":0,"server_offset_ms":0}`
			}
			if n == 3 && recover {
				status, body = 200, `{"samples":30,"server_offset_ms":-23000,"rtt_p50_us":1000,"rtt_p99_us":1500}`
			}
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}
		target := "http://localhost/jsxsd"
		m, e := c.FreshClock(t.Context(), target)
		if recover {
			if e != nil || m.Offset() != -23*time.Second {
				t.Fatal("did not recover")
			}
			_, e = c.FreshClock(t.Context(), target)
			if e != nil {
				t.Fatal(e)
			}
		} else {
			if e == nil || c.recentClock(target).Samples != 0 {
				t.Fatal("cached failed calibration")
			}
			if c.ExecuteJob(t.Context(), ExecuteJobRequest{RequireCalibration: true, BaseURL: target}) == nil {
				t.Fatal("submitted without clock")
			}
		}
		if hits.Load() != 3 {
			t.Fatalf("expected 3 checks, got %d", hits.Load())
		}
	}
}

type clockTransport func(*http.Request) (*http.Response, error)

func (f clockTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
