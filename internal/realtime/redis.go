package realtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const kickChannel = "socl:control:kick"

var _ Bus = (*RedisBus)(nil)

type RedisBus struct {
	rdb *redis.Client
}

func NewRedis(ctx context.Context, addr, password string) (*RedisBus, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     password,
		DialTimeout:  3 * time.Second,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 3 * time.Second,
	})
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}
	return &RedisBus{rdb: rdb}, nil
}

func userStreamKey(userID string) string { return "socl:stream:user:" + userID }
func captchaKey(nonce string) string     { return "socl:captcha:" + nonce }
func rateKey(key string) string          { return "socl:rl:" + key }
func clockKey(target string) string {
	sum := sha256.Sum256([]byte(target))
	return "socl:clock:" + hex.EncodeToString(sum[:8])
}

func (b *RedisBus) PublishUserEvent(ctx context.Context, userID, eventType string, payload any) (string, error) {
	evt := StreamEvent{
		Type:    eventType,
		At:      time.Now().UnixMilli(),
		Payload: payload,
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		return "", err
	}
	id, err := b.rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: userStreamKey(userID),
		MaxLen: 500,
		Approx: true,
		Values: map[string]any{"data": string(raw)},
	}).Result()
	return id, err
}

func (b *RedisBus) SubscribeUserStream(ctx context.Context, userID, lastID string) (<-chan StreamEvent, func(), error) {
	subCtx, cancel := context.WithCancel(ctx)
	kickSub := b.rdb.Subscribe(subCtx, kickChannel)
	// Confirm PubSub subscription before returning so no immediate kick is missed.
	if _, err := kickSub.ReceiveTimeout(subCtx, 2*time.Second); err != nil {
		_ = kickSub.Close()
		cancel()
		return nil, nil, err
	}

	ch := make(chan StreamEvent, 64)
	streamKey := userStreamKey(userID)
	cursor := lastID
	if cursor == "" {
		cursor = "$"
	}

	go func() {
		defer close(ch)
		defer func() { _ = kickSub.Close() }()
		kickCh := kickSub.Channel()
		for {
			select {
			case <-subCtx.Done():
				return
			case msg, ok := <-kickCh:
				if !ok {
					return
				}
				if msg.Payload == userID {
					return
				}
			default:
			}
			// Poll XREAD with short block so kick signals close the SSE promptly.
			res, err := b.rdb.XRead(subCtx, &redis.XReadArgs{
				Streams: []string{streamKey, cursor},
				Count:   50,
				Block:   500 * time.Millisecond,
			}).Result()
			if err != nil {
				if errors.Is(err, redis.Nil) {
					continue
				}
				if subCtx.Err() != nil {
					return
				}
				select {
				case <-subCtx.Done():
					return
				case <-time.After(250 * time.Millisecond):
				}
				continue
			}
			for _, st := range res {
				for _, msg := range st.Messages {
					cursor = msg.ID
					raw, _ := msg.Values["data"].(string)
					if raw == "" {
						continue
					}
					var evt StreamEvent
					if json.Unmarshal([]byte(raw), &evt) != nil {
						continue
					}
					evt.ID = msg.ID
					select {
					case ch <- evt:
					case <-subCtx.Done():
						return
					}
				}
			}
		}
	}()

	return ch, cancel, nil
}

func (b *RedisBus) PublishKick(ctx context.Context, userID string) error {
	return b.rdb.Publish(ctx, kickChannel, userID).Err()
}

func (b *RedisBus) StoreCaptchaSession(ctx context.Context, nonce, jsessionid string, ttl time.Duration) error {
	return b.rdb.Set(ctx, captchaKey(nonce), jsessionid, ttl).Err()
}

func (b *RedisBus) ConsumeCaptchaSession(ctx context.Context, nonce string) (string, error) {
	val, err := b.rdb.GetDel(ctx, captchaKey(nonce)).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	return val, err
}

func (b *RedisBus) AllowRateLimit(ctx context.Context, key string, limit int64, window time.Duration) (bool, error) {
	k := rateKey(key)
	pipe := b.rdb.TxPipeline()
	incr := pipe.Incr(ctx, k)
	pipe.ExpireNX(ctx, k, window)
	if _, err := pipe.Exec(ctx); err != nil {
		return false, err
	}
	return incr.Val() <= limit, nil
}

func (b *RedisBus) TryAcquireCooldown(ctx context.Context, key string, ttl time.Duration) (bool, time.Duration, error) {
	k := "socl:cd:" + key
	ok, err := b.rdb.SetNX(ctx, k, "1", ttl).Result()
	if err != nil {
		return false, 0, err
	}
	if ok {
		return true, 0, nil
	}
	pttl, err := b.rdb.PTTL(ctx, k).Result()
	if err != nil || pttl < 0 {
		return false, ttl, nil
	}
	return false, pttl, nil
}

func (b *RedisBus) ReleaseCooldown(ctx context.Context, key string) error {
	return b.rdb.Del(ctx, "socl:cd:"+key).Err()
}

func (b *RedisBus) GetClockCache(ctx context.Context, target string) (ClockSample, bool, error) {
	raw, err := b.rdb.Get(ctx, clockKey(target)).Result()
	if errors.Is(err, redis.Nil) {
		return ClockSample{}, false, nil
	}
	if err != nil {
		return ClockSample{}, false, err
	}
	var s ClockSample
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return ClockSample{}, false, nil
	}
	return s, true, nil
}

func (b *RedisBus) SetClockCache(ctx context.Context, target string, sample ClockSample, ttl time.Duration) error {
	raw, err := json.Marshal(sample)
	if err != nil {
		return err
	}
	return b.rdb.Set(ctx, clockKey(target), raw, ttl).Err()
}

func (b *RedisBus) InvalidateClockCache(ctx context.Context, target string) error {
	return b.rdb.Del(ctx, clockKey(target)).Err()
}

func (b *RedisBus) Ping(ctx context.Context) error { return b.rdb.Ping(ctx).Err() }
func (b *RedisBus) Close() error                   { return b.rdb.Close() }
