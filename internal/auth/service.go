package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"socl-x/internal/store"
)

const SessionCookieName = "socl_session"

type contextKey struct{}

// PortalClient is the seam decoupling auth & session coordination from JWXT HTTP details.
type PortalClient interface {
	FetchCaptcha(ctx context.Context) (tempSess string, img []byte, contentType string, err error)
	Login(ctx context.Context, tempSess, studentNo, password, captcha string) (cookie string, err error)
	AutoLogin(ctx context.Context, studentNo, password string, maxAttempts int) (cookie string, attempts int, err error)
	AutoLoginConfigured() bool
	VerifySession(ctx context.Context, cookie string) error
	FetchStudentProfile(ctx context.Context, cookie string) (studentNo string, realName string, err error)
}

var (
	ErrPortalSession     = errors.New("教务会话失效，请重新登录")
	ErrPortalCredentials = errors.New("学号或密码错误")
	ErrPortalBlocked     = errors.New("教务拒绝登录或账号受限")
	ErrPortalOCRMissing  = errors.New("自动验证码识别未配置")
	ErrRebindRequired    = errors.New("教务拒绝自动登录，请重新绑定账号")
	ErrReloginDeferred   = errors.New("教务重登暂未成功，稍后自动重试")
	ErrIdentityMismatch  = errors.New("提交的学号与教务验证身份不一致")
)

type Service struct {
	store store.IdentityStore
	vault *Vault
	cfg   SecurityConfig
}

func NewService(s store.IdentityStore, v *Vault, cfg SecurityConfig) *Service {
	return &Service{store: s, vault: v, cfg: cfg}
}

func (s *Service) isAdmin(studentNo string) bool {
	return s.cfg.Admins[studentNo]
}

func (s *Service) IsBootstrapAdmin(studentNo string) bool {
	return s.cfg.Admins[studentNo]
}

func (s *Service) DefaultInviteRequired() bool {
	return s.cfg.InviteRequired
}

func (s *Service) effectiveInviteRequired(ctx context.Context) bool {
	if ss, ok := s.store.(store.ScheduleStore); ok {
		if gs, err := ss.GetGlobalSettings(ctx); err == nil && gs != nil && gs.InviteRequired != nil {
			return *gs.InviteRequired
		}
	}
	return s.cfg.InviteRequired
}

// LoginWithVerifiedCookie enforces that identity comes strictly from the portal profile.
func (s *Service) LoginWithVerifiedCookie(
	ctx context.Context,
	portal PortalClient,
	claimedStudentNo, cookie, password, inviteCode string,
	nowMs int64,
) (*store.User, string, error) {
	cookie = strings.TrimSpace(strings.TrimPrefix(cookie, "JSESSIONID="))
	if cookie == "" {
		return nil, "", errors.New("JSESSIONID 不能为空")
	}
	if err := portal.VerifySession(ctx, cookie); err != nil {
		return nil, "", err
	}
	verifiedID, realName, err := portal.FetchStudentProfile(ctx, cookie)
	verifiedID = strings.TrimSpace(verifiedID)
	if err != nil || verifiedID == "" {
		return nil, "", errors.New("无法从教务验证学号身份，拒绝登录")
	}
	claimed := strings.TrimSpace(claimedStudentNo)
	if claimed != "" && claimed != verifiedID {
		return nil, "", ErrIdentityMismatch
	}

	pwCipher := ""
	if password != "" {
		pwCipher, err = s.vault.Encrypt(password)
		if err != nil {
			return nil, "", fmt.Errorf("加密凭据失败: %w", err)
		}
	}
	ckCipher, err := s.vault.Encrypt(cookie)
	if err != nil {
		return nil, "", fmt.Errorf("加密会话失败: %w", err)
	}

	u, _, err := s.store.EnrollOrGetUser(
		ctx, verifiedID, strings.TrimSpace(realName), "user", strings.TrimSpace(inviteCode),
		s.effectiveInviteRequired(ctx), s.isAdmin(verifiedID), nowMs,
	)
	if err != nil {
		return nil, "", err
	}

	if err := s.store.UpsertJwxtAccount(ctx, store.JwxtAccount{
		UserID:                  u.ID,
		StudentNo:               verifiedID,
		PasswordCiphertext:      pwCipher,
		SessionCookieCiphertext: ckCipher,
		LastVerifiedAt:          nowMs,
		Status:                  store.JwxtActive,
		LastError:               "",
		UpdatedAt:               nowMs,
	}); err != nil {
		return nil, "", fmt.Errorf("保存教务绑定失败: %w", err)
	}

	rawToken, err := s.issueSession(ctx, u.ID, nowMs)
	if err != nil {
		return nil, "", err
	}
	return u, rawToken, nil
}

// BindVerifiedCookie updates an existing authenticated Student's CampusSession ONLY if
// the verified portal student number matches user.Username exactly.
func (s *Service) BindVerifiedCookie(
	ctx context.Context,
	portal PortalClient,
	user *store.User,
	claimedStudentNo, cookie, password string,
	nowMs int64,
) error {
	cookie = strings.TrimSpace(strings.TrimPrefix(cookie, "JSESSIONID="))
	if cookie == "" {
		return errors.New("JSESSIONID 不能为空")
	}
	if err := portal.VerifySession(ctx, cookie); err != nil {
		return err
	}
	verifiedID, _, err := portal.FetchStudentProfile(ctx, cookie)
	verifiedID = strings.TrimSpace(verifiedID)
	if err != nil || verifiedID == "" {
		return errors.New("无法验证教务学号身份，未覆盖现有连接")
	}
	if verifiedID != user.Username {
		return ErrIdentityMismatch
	}
	if claimed := strings.TrimSpace(claimedStudentNo); claimed != "" && claimed != verifiedID {
		return ErrIdentityMismatch
	}

	pwCipher := ""
	if password != "" {
		pwCipher, err = s.vault.Encrypt(password)
		if err != nil {
			return fmt.Errorf("加密凭据失败: %w", err)
		}
	}
	ckCipher, err := s.vault.Encrypt(cookie)
	if err != nil {
		return fmt.Errorf("加密会话失败: %w", err)
	}
	return s.store.UpsertJwxtAccount(ctx, store.JwxtAccount{
		UserID:                  user.ID,
		StudentNo:               verifiedID,
		PasswordCiphertext:      pwCipher,
		SessionCookieCiphertext: ckCipher,
		LastVerifiedAt:          nowMs,
		Status:                  store.JwxtActive,
		LastError:               "",
		UpdatedAt:               nowMs,
	})
}

func (s *Service) Logout(ctx context.Context, rawToken string) {
	if rawToken != "" {
		_ = s.store.DeleteSession(ctx, HashSessionToken(rawToken))
	}
}

func (s *Service) issueSession(ctx context.Context, userID string, nowMs int64) (string, error) {
	raw, err := RandomToken(32)
	if err != nil {
		return "", err
	}
	expiresAt := nowMs + int64((7*24*time.Hour)/time.Millisecond)
	if err := s.store.CreateSession(ctx, HashSessionToken(raw), userID, expiresAt, nowMs); err != nil {
		return "", err
	}
	return raw, nil
}

func (s *Service) SetSessionCookie(w http.ResponseWriter, rawToken string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawToken,
		Path:     s.cfg.CookiePath,
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   7 * 24 * 3600,
	})
}

func (s *Service) ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     s.cfg.CookiePath,
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (s *Service) CookiePath() string  { return s.cfg.CookiePath }
func (s *Service) CookieSecure() bool  { return s.cfg.CookieSecure }

func (s *Service) RequireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(SessionCookieName)
		if err != nil || c.Value == "" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		u, err := s.store.GetSessionUser(r.Context(), HashSessionToken(c.Value), time.Now().UnixMilli())
		if err != nil {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		ctx := context.WithValue(r.Context(), contextKey{}, u)
		next(w, r.WithContext(ctx))
	}
}

func (s *Service) RequireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return s.RequireAuth(func(w http.ResponseWriter, r *http.Request) {
		u, ok := UserFromContext(r.Context())
		if !ok || u.Role != "admin" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
			return
		}
		next(w, r)
	})
}

func UserFromContext(ctx context.Context) (*store.User, bool) {
	u, ok := ctx.Value(contextKey{}).(*store.User)
	return u, ok
}
