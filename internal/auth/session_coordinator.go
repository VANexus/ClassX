package auth

import (
	"context"
	"errors"
	"log"
	"math/rand/v2"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
	"socl-x/internal/realtime"
	"socl-x/internal/store"
)

// SessionCoordinator is the single shared owner of CampusSession verification and renewal.
// It uses context.WithoutCancel inside singleflight so one cancelled caller never aborts peers.
type SessionCoordinator struct {
	store  store.IdentityStore
	vault  *Vault
	portal PortalClient
	bus    realtime.Bus

	sf singleflight.Group
}

func NewSessionCoordinator(s store.IdentityStore, v *Vault, p PortalClient, b realtime.Bus) *SessionCoordinator {
	return &SessionCoordinator{store: s, vault: v, portal: p, bus: b}
}

func (c *SessionCoordinator) Run(ctx context.Context) {
	for {
		jitter := time.Duration(rand.IntN(30)) * time.Second
		select {
		case <-ctx.Done():
			return
		case <-time.After(3*time.Minute + jitter):
			c.PingAll(ctx)
		}
	}
}

func (c *SessionCoordinator) PingAll(ctx context.Context) {
	ids, err := c.store.HeartbeatUsers(ctx)
	if err != nil {
		log.Print("读取教务保活账号失败")
		return
	}
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return
		}
		wg.Go(func() {
			defer func() { <-sem }()
			_, _ = c.Ensure(ctx, id)
		})
	}
	wg.Wait()
}

// Ensure validates the live session and safely coalesces concurrent checks per user.
func (c *SessionCoordinator) Ensure(ctx context.Context, userID string) (string, error) {
	ch := c.sf.DoChan(userID, func() (any, error) {
		// Isolate shared check from any single caller's cancellation.
		checkCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 24*time.Second)
		defer cancel()
		return c.check(checkCtx, userID)
	})
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case r := <-ch:
		if r.Err != nil {
			return "", r.Err
		}
		return r.Val.(string), nil
	}
}

func (c *SessionCoordinator) check(ctx context.Context, userID string) (string, error) {
	u, err := c.store.GetUserByID(ctx, userID)
	if err != nil || u.Disabled {
		return "", errors.New("账号不可用")
	}
	acc, err := c.store.GetJwxtAccount(ctx, userID)
	if err != nil || acc.Status == store.JwxtDisconnected {
		return "", errors.New("未连接教务系统")
	}
	if acc.Status == store.JwxtRebindRequired {
		return "", ErrRebindRequired
	}

	cipher := acc.SessionCookieCiphertext
	cookie, decErr := c.vault.Decrypt(cipher)
	if decErr != nil || cookie == "" {
		err = ErrPortalSession
	} else {
		err = c.portal.VerifySession(ctx, cookie)
	}

	renewed := false
	status := store.JwxtActive
	message := ""
	event := "session_heartbeat"

	if errors.Is(err, ErrPortalSession) {
		pw, pwErr := c.vault.Decrypt(acc.PasswordCiphertext)
		if pwErr == nil && pw != "" && c.portal.AutoLoginConfigured() {
			newCookie, _, loginErr := c.portal.AutoLogin(ctx, acc.StudentNo, pw, 4)
			switch {
			case errors.Is(loginErr, ErrPortalCredentials) || errors.Is(loginErr, ErrPortalBlocked):
				err = ErrRebindRequired
				status = store.JwxtRebindRequired
				message = ErrRebindRequired.Error()
				event = "session_expired"
			case loginErr != nil:
				err = ErrReloginDeferred
				status = store.JwxtExpired
				message = ErrReloginDeferred.Error()
				event = "session_expired"
			default:
				if vErr := c.portal.VerifySession(ctx, newCookie); vErr != nil {
					err = ErrReloginDeferred
					status = store.JwxtExpired
					message = ErrReloginDeferred.Error()
					event = "session_expired"
				} else {
					enc, eErr := c.vault.Encrypt(newCookie)
					if eErr != nil {
						return "", errors.New("教务会话保存失败")
					}
					cookie = newCookie
					cipher = enc
					renewed = true
					err = nil
				}
			}
		} else {
			status = store.JwxtExpired
			message = ErrPortalSession.Error()
			event = "session_expired"
		}
	} else if err != nil {
		// Transient portal outage is not evidence that the session expired.
		return "", err
	}

	now := time.Now().UnixMilli()
	updated, saveErr := c.store.SaveSessionCheck(ctx, *acc, cipher, status, message, now)
	if saveErr != nil {
		return "", errors.New("教务会话状态保存失败")
	}
	if !updated {
		// Concurrent manual re-login won the CAS race; adopt the fresh active session if present.
		latest, lErr := c.store.GetJwxtAccount(ctx, userID)
		if lErr == nil && latest.Status == store.JwxtActive {
			if fresh, dErr := c.vault.Decrypt(latest.SessionCookieCiphertext); dErr == nil && fresh != "" {
				return fresh, nil
			}
		}
		return "", errors.New("教务会话状态已变化，请重试")
	}
	if c.bus != nil {
		_, _ = c.bus.PublishUserEvent(ctx, userID, event, map[string]any{
			"status":     status,
			"verifiedAt": now,
			"relogin":    renewed,
			"message":    message,
		})
	}
	if err != nil {
		return "", err
	}
	return cookie, nil
}
