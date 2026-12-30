package engineclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"
	"socl-x/internal/realtime"
)

const ClockCacheTTL = 30 * time.Second

type Client struct {
	sockPath     string
	http         *http.Client
	bus          realtime.Bus
	calibrations singleflight.Group
}

func New(sockPath string, bus realtime.Bus) *Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	tr := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", sockPath)
		},
		MaxIdleConns:        32,
		MaxIdleConnsPerHost: 32,
		IdleConnTimeout:     60 * time.Second,
	}
	return &Client{
		sockPath: sockPath,
		bus:      bus,
		http:     &http.Client{Transport: tr},
	}
}

type HealthResponse struct {
	OK         bool   `json:"ok"`
	Engine     string `json:"engine"`
	Version    string `json:"version"`
	ActiveJobs int    `json:"active_jobs"`
	UptimeMs   int64  `json:"uptime_ms"`
}

type CalibrationResult struct {
	ServerOffsetMs float64 `json:"server_offset_ms"`
	RTTP50Us       uint64  `json:"rtt_p50_us"`
	RTTP99Us       uint64  `json:"rtt_p99_us"`
	JitterUs       uint64  `json:"jitter_us"`
	Samples        int     `json:"samples"`
}

func (m CalibrationResult) Offset() time.Duration {
	return time.Duration(m.ServerOffsetMs * float64(time.Millisecond))
}

func (m CalibrationResult) Usable() bool {
	return m.Samples >= 2 &&
		m.RTTP50Us > 0 &&
		m.RTTP99Us >= m.RTTP50Us &&
		m.RTTP99Us <= 250_000 &&
		!math.IsNaN(m.ServerOffsetMs) &&
		!math.IsInf(m.ServerOffsetMs, 0) &&
		math.Abs(m.ServerOffsetMs) <= 30_000
}

type TargetCandidate struct {
	Cxxdlx   int    `json:"cxxdlx"`
	TargetID string `json:"target_id"`
	ClassID  string `json:"class_id"`
	Endpoint string `json:"endpoint"`
	Name     string `json:"name"`
}

type TargetGroup struct {
	GroupKey   string            `json:"group_key"`
	Candidates []TargetCandidate `json:"candidates"`
}

type ExecuteJobRequest struct {
	RequireCalibration  bool          `json:"require_calibration"`
	BatchID             string        `json:"batch_id"`
	JobID               string        `json:"job_id"`
	RunID               string        `json:"run_id"`
	BaseURL             string        `json:"base_url"`
	JSESSIONID          string        `json:"jsessionid"`
	FireAtUnixMs        int64         `json:"fire_at_unix_ms"`
	LeadMs              int64         `json:"lead_ms"`
	WaveIntervalMs      uint64        `json:"wave_interval_ms"`
	MaxWaves            int           `json:"max_waves"`
	MaxConcurrentGroups int           `json:"max_concurrent_groups"`
	FallbackOnConflict  bool          `json:"fallback_on_conflict"`
	ServerOffsetMs      float64       `json:"server_offset_ms"`
	RTTP50Us            uint64        `json:"rtt_p50_us"`
	Groups              []TargetGroup `json:"groups"`
}

type JobStatusResponse struct {
	JobID          string  `json:"job_id"`
	RunID          string  `json:"run_id"`
	State          string  `json:"state"`
	LastSeq        uint64  `json:"last_seq"`
	FinishedStatus *string `json:"finished_status"`
	Acked          bool    `json:"acked"`
	CreatedAtMs    int64   `json:"created_at_ms"`
}

type ExecutionEvent struct {
	Seq            uint64  `json:"seq"`
	Type           string  `json:"type"`
	JobID          string  `json:"job_id"`
	GroupKey       string  `json:"group_key,omitempty"`
	TargetID       string  `json:"target_id,omitempty"`
	ClassID        string  `json:"class_id,omitempty"`
	Wave           int     `json:"wave,omitempty"`
	StatusCode     int     `json:"status_code,omitempty"`
	Success        bool    `json:"success,omitempty"`
	Outcome        string  `json:"outcome,omitempty"`
	Message        string  `json:"message,omitempty"`
	LatencyUs      uint64  `json:"latency_us,omitempty"`
	Reason         string  `json:"reason,omitempty"`
	Status         string  `json:"status,omitempty"`
	ServerOffsetMs float64 `json:"server_offset_ms,omitempty"`
	RTTP50Us       uint64  `json:"rtt_p50_us,omitempty"`
	RTTP99Us       uint64  `json:"rtt_p99_us,omitempty"`
	JitterUs       uint64  `json:"jitter_us,omitempty"`
	Groups         int     `json:"groups,omitempty"`
	Candidates     int     `json:"candidates,omitempty"`
	AtUnixMs       int64   `json:"at_unix_ms"`
}

var (
	ErrStreamIncomplete = errors.New("engine event stream ended before job_finished")
	ErrNotFound         = errors.New("engine job not found")
)

func (c *Client) Health(ctx context.Context) (*HealthResponse, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "http://engine/health", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("engine health status %d", resp.StatusCode)
	}
	var out HealthResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) Calibrate(ctx context.Context, targetURL string, samples int) (*CalibrationResult, error) {
	// Generous 10s ceiling covers up to 54 HEAD probes when |offset| > 5s.
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	payload, _ := json.Marshal(map[string]any{
		"target_url": targetURL,
		"samples":    samples,
	})
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, "http://engine/v3/calibrate", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("calibrate failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var out CalibrationResult
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if !out.Usable() {
		return nil, errors.New("校时样本不可靠")
	}
	if c.bus != nil {
		_ = c.bus.SetClockCache(context.WithoutCancel(ctx), targetURL, realtime.ClockSample{
			ServerOffsetMs: out.ServerOffsetMs,
			RTTP50Us:       out.RTTP50Us,
			RTTP99Us:       out.RTTP99Us,
			JitterUs:       out.JitterUs,
			Samples:        out.Samples,
		}, ClockCacheTTL)
	}
	return &out, nil
}

// CachedClock returns a recent Redis-cached calibration if available and usable.
func (c *Client) CachedClock(ctx context.Context, target string) (CalibrationResult, bool) {
	if c.bus == nil {
		return CalibrationResult{}, false
	}
	s, ok, err := c.bus.GetClockCache(ctx, target)
	if err != nil || !ok {
		return CalibrationResult{}, false
	}
	res := CalibrationResult{
		ServerOffsetMs: s.ServerOffsetMs,
		RTTP50Us:       s.RTTP50Us,
		RTTP99Us:       s.RTTP99Us,
		JitterUs:       s.JitterUs,
		Samples:        s.Samples,
	}
	return res, res.Usable()
}

// FreshClock coalesces calibrations per target URL. Setting forceRefresh=true bypasses
// cached samples (used by Phase 2 T-12s preflight verification).
func (c *Client) FreshClock(ctx context.Context, target string, forceRefresh bool) (CalibrationResult, error) {
	if !forceRefresh {
		if recent, ok := c.CachedClock(ctx, target); ok {
			return recent, nil
		}
	}
	key := target
	if forceRefresh {
		key = target + ":fresh"
	}
	result := c.calibrations.DoChan(key, func() (any, error) {
		if !forceRefresh {
			if recent, ok := c.CachedClock(context.WithoutCancel(ctx), target); ok {
				return recent, nil
			}
		}
		probe, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Second)
		defer cancel()
		for attempt := 0; attempt < 3; attempt++ {
			if attempt > 0 {
				select {
				case <-probe.Done():
					return nil, probe.Err()
				case <-time.After(time.Duration(attempt) * 350 * time.Millisecond):
				}
			}
			if m, err := c.Calibrate(probe, target, 22); err == nil {
				return *m, nil
			}
		}
		return nil, errors.New("教务校时连续三次失败，定时任务未提交")
	})
	select {
	case <-ctx.Done():
		return CalibrationResult{}, ctx.Err()
	case r := <-result:
		if r.Err != nil {
			return CalibrationResult{}, r.Err
		}
		return r.Val.(CalibrationResult), nil
	}
}

func (c *Client) Warm(ctx context.Context, jobID, baseURL string, count int) error {
	reqCtx, cancel := context.WithTimeout(ctx, 600*time.Millisecond)
	defer cancel()
	data, _ := json.Marshal(map[string]any{"job_id": jobID, "base_url": baseURL, "count": count})
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, "http://engine/v3/jobs/warm", bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("engine warm returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func (c *Client) ExecuteJob(ctx context.Context, job ExecuteJobRequest) error {
	if job.RequireCalibration && (job.RTTP50Us == 0 || job.RTTP50Us > 250_000 || math.Abs(job.ServerOffsetMs) > 30_000) {
		return errors.New("缺少可靠教务校时结果，定时任务未提交")
	}
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	payload, err := json.Marshal(job)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, "http://engine/v3/jobs/execute", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("engine rejected submission (HTTP %d)", resp.StatusCode)
	}
	return nil
}

func (c *Client) GetJobStatus(ctx context.Context, jobID string) (*JobStatusResponse, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "http://engine/v3/jobs/"+jobID, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("engine status HTTP %d", resp.StatusCode)
	}
	var out JobStatusResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) CancelJob(ctx context.Context, jobID, runID string) error {
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	target := "http://engine/v3/jobs/" + url.PathEscape(jobID) + "/cancel"
	if runID != "" {
		target += "?run_id=" + url.QueryEscape(runID)
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, target, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("engine cancel HTTP %d", resp.StatusCode)
	}
	return nil
}

func (c *Client) AckJob(ctx context.Context, jobID string) error {
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, "http://engine/v3/jobs/"+jobID+"/ack", nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("engine ack HTTP %d", resp.StatusCode)
	}
	return nil
}

func (c *Client) StreamEvents(ctx context.Context, jobID string, afterSeq uint64, onEvent func(ExecutionEvent) error) error {
	urlStr := "http://engine/v3/jobs/" + jobID + "/events?after_seq=" + strconv.FormatUint(afterSeq, 10)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("events stream status %d", resp.StatusCode)
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 512*1024)
	sawFinish := false
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		raw := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if raw == "" {
			continue
		}
		var evt ExecutionEvent
		if err := json.Unmarshal([]byte(raw), &evt); err != nil {
			continue
		}
		if err := onEvent(evt); err != nil {
			return err
		}
		if evt.Type == "job_finished" {
			sawFinish = true
			return nil
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if !sawFinish {
		return ErrStreamIncomplete
	}
	return nil
}
