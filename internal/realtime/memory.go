package realtime

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

var _ Bus = (*MemoryBus)(nil)

type capEntry struct {
	val string
	exp time.Time
}

type rateEntry struct {
	count int64
	exp   time.Time
}

type clockEntry struct {
	sample ClockSample
	exp    time.Time
}

type memSub struct {
	ch     chan StreamEvent
	cancel context.CancelFunc
	once   sync.Once
}

func (s *memSub) close() {
	s.once.Do(func() {
		s.cancel()
		close(s.ch)
	})
}

type MemoryBus struct {
	mu      sync.Mutex
	seq     int64
	streams map[string][]StreamEvent
	subs    map[string]map[*memSub]struct{}
	captcha map[string]capEntry
	rates     map[string]rateEntry
	cooldowns map[string]time.Time
	clocks    map[string]clockEntry
}

func NewMemory() *MemoryBus {
	return &MemoryBus{
		streams: make(map[string][]StreamEvent),
		subs:    make(map[string]map[*memSub]struct{}),
		captcha: make(map[string]capEntry),
		rates:     make(map[string]rateEntry),
		cooldowns: make(map[string]time.Time),
		clocks:    make(map[string]clockEntry),
	}
}

func parseSeq(id string) int64 {
	if id == "" || id == "$" {
		return -1
	}
	if i := strings.IndexByte(id, '-'); i >= 0 {
		id = id[:i]
	}
	n, _ := strconv.ParseInt(id, 10, 64)
	return n
}

func (m *MemoryBus) PublishUserEvent(_ context.Context, userID, eventType string, payload any) (string, error) {
	m.mu.Lock()
	m.seq++
	id := fmt.Sprintf("%d-0", m.seq)
	evt := StreamEvent{ID: id, Type: eventType, At: time.Now().UnixMilli(), Payload: payload}
	buf := append(m.streams[userID], evt)
	if len(buf) > 500 {
		buf = buf[len(buf)-500:]
	}
	m.streams[userID] = buf
	targets := make([]*memSub, 0, len(m.subs[userID]))
	for s := range m.subs[userID] {
		targets = append(targets, s)
	}
	m.mu.Unlock()

	for _, s := range targets {
		select {
		case s.ch <- evt:
		default:
		}
	}
	return id, nil
}

func (m *MemoryBus) SubscribeUserStream(ctx context.Context, userID, lastID string) (<-chan StreamEvent, func(), error) {
	subCtx, cancel := context.WithCancel(ctx)
	s := &memSub{ch: make(chan StreamEvent, 64), cancel: cancel}

	m.mu.Lock()
	if m.subs[userID] == nil {
		m.subs[userID] = make(map[*memSub]struct{})
	}
	m.subs[userID][s] = struct{}{}
	after := parseSeq(lastID)
	if after >= 0 {
		for _, evt := range m.streams[userID] {
			if parseSeq(evt.ID) > after {
				select {
				case s.ch <- evt:
				default:
				}
			}
		}
	}
	m.mu.Unlock()

	unsub := func() {
		m.mu.Lock()
		if set := m.subs[userID]; set != nil {
			delete(set, s)
			if len(set) == 0 {
				delete(m.subs, userID)
			}
		}
		m.mu.Unlock()
		s.close()
	}
	go func() {
		<-subCtx.Done()
		unsub()
	}()
	return s.ch, unsub, nil
}

func (m *MemoryBus) PublishKick(_ context.Context, userID string) error {
	m.mu.Lock()
	var targets []*memSub
	for s := range m.subs[userID] {
		targets = append(targets, s)
	}
	delete(m.subs, userID)
	m.mu.Unlock()
	for _, s := range targets {
		s.close()
	}
	return nil
}

func (m *MemoryBus) StoreCaptchaSession(_ context.Context, nonce, jsessionid string, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.captcha[nonce] = capEntry{val: jsessionid, exp: time.Now().Add(ttl)}
	return nil
}

func (m *MemoryBus) ConsumeCaptchaSession(_ context.Context, nonce string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.captcha[nonce]
	delete(m.captcha, nonce)
	if !ok || time.Now().After(e.exp) {
		return "", nil
	}
	return e.val, nil
}

func (m *MemoryBus) AllowRateLimit(_ context.Context, key string, limit int64, window time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	e, ok := m.rates[key]
	if !ok || now.After(e.exp) {
		e = rateEntry{count: 1, exp: now.Add(window)}
	} else {
		e.count++
	}
	m.rates[key] = e
	return e.count <= limit, nil
}

func (m *MemoryBus) TryAcquireCooldown(_ context.Context, key string, ttl time.Duration) (bool, time.Duration, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	if exp, ok := m.cooldowns[key]; ok && now.Before(exp) {
		return false, exp.Sub(now), nil
	}
	m.cooldowns[key] = now.Add(ttl)
	return true, 0, nil
}

func (m *MemoryBus) ReleaseCooldown(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.cooldowns, key)
	return nil
}

func (m *MemoryBus) GetClockCache(_ context.Context, target string) (ClockSample, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.clocks[target]
	if !ok || time.Now().After(e.exp) {
		return ClockSample{}, false, nil
	}
	return e.sample, true, nil
}

func (m *MemoryBus) SetClockCache(_ context.Context, target string, sample ClockSample, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clocks[target] = clockEntry{sample: sample, exp: time.Now().Add(ttl)}
	return nil
}

func (m *MemoryBus) InvalidateClockCache(_ context.Context, target string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.clocks, target)
	return nil
}

func (m *MemoryBus) Ping(context.Context) error { return nil }
func (m *MemoryBus) Close() error               { return nil }
