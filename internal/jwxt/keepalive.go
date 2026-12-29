package jwxt

import (
	"context"
	"errors"
	"log"
	"math/rand/v2"
	"time"

	"socl-x/internal/auth"
	"socl-x/internal/store"
	"socl-x/internal/telemetry"
)

type KeepAlive struct {
	store  *store.Store
	vault  *auth.Vault
	client *Client
	hub    *telemetry.Hub
}

func NewKeepAlive(s *store.Store, v *auth.Vault, c *Client, h *telemetry.Hub) *KeepAlive {
	return &KeepAlive{store: s, vault: v, client: c, hub: h}
}

func (k *KeepAlive) Run(ctx context.Context) {
	for {
		jitter := time.Duration(rand.IntN(30)) * time.Second
		select {
		case <-ctx.Done():
			return
		case <-time.After(3*time.Minute + jitter):
			k.pingAll(ctx)
		}
	}
}

func (k *KeepAlive) pingAll(ctx context.Context) {
	ids, err := k.store.HeartbeatUsers(ctx)
	if err != nil {
		log.Print("读取教务保活账号失败")
		return
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		_, _ = k.Ensure(ctx, id)
	}
}

var ErrRebind = errors.New("教务拒绝自动登录，请重新绑定账号")
var ErrRelogin = errors.New("教务重登暂未成功，稍后自动重试")

// Ensure performs a live check even when the account is marked active.
// Heartbeats and scheduled jobs share one in-flight check per user.
func (k *KeepAlive) Ensure(ctx context.Context, userID string) (string, error) {
	ch := k.client.sessionChecks.DoChan(userID, func() (any, error) {
		check, cancel := context.WithTimeout(ctx, 24*time.Second)
		defer cancel()
		return k.check(check, userID)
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

func (k *KeepAlive) check(ctx context.Context, userID string) (string, error) {
	u, err := k.store.GetUserByID(ctx, userID)
	if err != nil || u.Disabled {
		return "", errors.New("账号不可用")
	}
	acc, err := k.store.GetJwxtAccount(ctx, userID)
	if err != nil || (acc.Status != "active" && acc.Status != "expired") {
		return "", errors.New("未连接教务系统")
	}
	if acc.Status == "expired" && acc.LastError == ErrRebind.Error() {
		return "", ErrRebind
	}
	cipher := acc.SessionCookieCiphertext
	cookie, err := k.vault.Decrypt(cipher)
	if err != nil || cookie == "" {
		err = ErrSession
	} else {
		err = k.client.verifySession(ctx, cookie)
	}
	renewed := false
	if errors.Is(err, ErrSession) {
		pw, decErr := k.vault.Decrypt(acc.PasswordCiphertext)
		if decErr == nil && pw != "" && k.client.AutoLoginConfigured() {
			result, loginErr := k.client.AutoLogin(ctx, acc.StudentNo, pw, 4)
			switch {
			case errors.Is(loginErr, ErrCredentials) || errors.Is(loginErr, ErrLoginBlocked):
				err = ErrRebind
			case loginErr != nil:
				err = ErrRelogin
			default:
				cookie = result.Cookie
				if e := k.client.verifySession(ctx, cookie); e != nil {
					err = ErrRelogin
				} else {
					cipher, err = k.vault.Encrypt(cookie)
					if err != nil {
						return "", errors.New("教务会话保存失败")
					}
					renewed = true
				}
			}
		}
	} else if err != nil {
		// An unavailable portal is not evidence that the password needs resending.
		return "", err
	}
	status, message, event := "active", "", "session_heartbeat"
	if err != nil {
		status, message, event = "expired", err.Error(), "session_expired"
	}
	now := time.Now().UnixMilli()
	if e := k.store.SaveSessionCheck(ctx, *acc, cipher, status, message, now); e != nil {
		return "", errors.New("教务会话状态已变化或保存失败")
	}
	k.hub.Publish(userID, event, map[string]any{"status": status, "verifiedAt": now, "relogin": renewed, "message": message})
	if err != nil {
		return "", err
	}
	return cookie, nil
}
