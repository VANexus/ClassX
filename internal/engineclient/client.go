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
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

type Client struct {
	sockPath     string
	http         *http.Client
	calibrations singleflight.Group
	clockMu      sync.Mutex
	clockTarget  string
	clockAt      time.Time
	clock        CalibrationResult
}

func New(sockPath string) *Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	tr := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", sockPath)
		},
		MaxIdleConns:        16,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     60 * time.Second,
	}
	return &Client{
		sockPath: sockPath,
		http:     &http.Client{Transport: tr},
	}
}

type HealthResponse struct {
	OK      bool   `json:"ok"`
	Engine  string `json:"engine"`
	Version string `json:"version"`
}

type CalibrationResult struct {
	ServerOffsetMs float64 `json:"server_offset_ms"`
	RTTP50Us       uint64  `json:"rtt_p50_us"`
	RTTP99Us       uint64  `json:"rtt_p99_us"`
	JitterUs       uint64  `json:"jitter_us"`
	Samples        int     `json:"samples"`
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
	BaseURL             string        `json:"base_url"`
	JSESSIONID          string        `json:"jsessionid"`
	FireAtUnixMs        int64         `json:"fire_at_unix_ms"`
	LeadMs              int64         `json:"lead_ms"`
	WaveIntervalMs      uint64        `json:"wave_interval_ms"`
	MaxWaves            int           `json:"max_waves"`
	MaxConcurrentGroups int           `json:"max_concurrent_groups"`
	ServerOffsetMs      float64       `json:"server_offset_ms"`
	RTTP50Us            uint64        `json:"rtt_p50_us"`
	Groups              []TargetGroup `json:"groups"`
}

type ExecutionEvent struct {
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

func (c *Client) Health(ctx context.Context) (*HealthResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://engine/health", nil)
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
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	payload, _ := json.Marshal(map[string]any{
		"target_url": targetURL,
		"samples":    samples,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://engine/calibrate", bytes.NewReader(payload))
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
	if !out.usable() {
		return nil, errors.New("校时样本不可靠")
	}
	c.clockMu.Lock()
	c.clockTarget, c.clockAt, c.clock = targetURL, time.Now(), out
	c.clockMu.Unlock()
	return &out, nil
}

func (c *Client) recentClock(target string) CalibrationResult {
	c.clockMu.Lock()
	defer c.clockMu.Unlock()
	if target == c.clockTarget && time.Since(c.clockAt) < 30*time.Second {
		return c.clock
	}
	return CalibrationResult{}
}

func (m CalibrationResult) Offset() time.Duration {
	return time.Duration(m.ServerOffsetMs * float64(time.Millisecond))
}

func (c *Client) ClockOffset(target string) time.Duration {
	return c.recentClock(target).Offset()
}

func (m CalibrationResult) usable() bool {
	return m.Samples >= 2 && m.RTTP50Us > 0 && m.RTTP99Us >= m.RTTP50Us && m.RTTP99Us <= 250000 && math.Abs(m.ServerOffsetMs) <= 30000
}

// FreshClock coalesces jobs for the same school. A zero offset is a valid
// result only when it came from a successful, recent measurement.
func (c *Client) FreshClock(ctx context.Context, target string) (CalibrationResult, error) {
	result := c.calibrations.DoChan(target, func() (any, error) {
		if recent := c.recentClock(target); recent.usable() {
			return recent, nil
		}
		// One cancelled job must not cancel calibration for other users.
		probe, cancel := context.WithTimeout(context.WithoutCancel(ctx), 17*time.Second)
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

func (c *Client) ExecuteJob(ctx context.Context, job ExecuteJobRequest) error {
	if job.RequireCalibration && (job.RTTP50Us == 0 || job.RTTP50Us > 250000 || math.Abs(job.ServerOffsetMs) > 30000) {
		return errors.New("缺少可靠教务校时结果，定时任务未提交")
	}
	payload, err := json.Marshal(job)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://engine/v2/jobs/execute", bytes.NewReader(payload))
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

func (c *Client) CancelJob(ctx context.Context, jobID string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://engine/jobs/"+jobID+"/cancel", nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

func (c *Client) StreamEvents(ctx context.Context, jobID string, onEvent func(ExecutionEvent)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://engine/events/"+jobID, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("events stream status %d", resp.StatusCode)
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 512*1024)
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
		onEvent(evt)
		if evt.Type == "job_finished" {
			return nil
		}
	}
	return scanner.Err()
}

// Warm starts a connection only. Selection parameters and credentials are
// handed to the engine separately, after all required checks.
func (c *Client) Warm(ctx context.Context, jobID, base string) error {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	data, _ := json.Marshal(map[string]string{"job_id": jobID, "base_url": base})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://engine/v2/jobs/warm", bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 204 {
		return errors.New("连接预热未完成")
	}
	return nil
}
