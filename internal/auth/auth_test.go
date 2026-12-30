package auth

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"socl-x/internal/realtime"
	"socl-x/internal/store"
	"socl-x/internal/store/memory"
)

type fakePortal struct {
	mu       sync.Mutex
	profiles map[string]struct{ id, name string }
	valid    map[string]bool
	verifyFn func(ctx context.Context, cookie string) error
	calls    atomic.Int32
}

func (f *fakePortal) FetchCaptcha(context.Context) (string, []byte, string, error) {
	return "cap", []byte("img"), "image/jpeg", nil
}
func (f *fakePortal) Login(context.Context, string, string, string, string) (string, error) {
	return "ck", nil
}
func (f *fakePortal) AutoLogin(context.Context, string, string, int) (string, int, error) {
	return "ck-new", 1, nil
}
func (f *fakePortal) AutoLoginConfigured() bool { return true }
func (f *fakePortal) VerifySession(ctx context.Context, cookie string) error {
	f.calls.Add(1)
	if f.verifyFn != nil {
		return f.verifyFn(ctx, cookie)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.valid[cookie] {
		return nil
	}
	return ErrPortalSession
}
func (f *fakePortal) FetchStudentProfile(_ context.Context, cookie string) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.profiles[cookie]
	if !ok {
		return "", "", errors.New("unknown")
	}
	return p.id, p.name, nil
}

func TestVaultHKDFRoundtripAndTamperReject(t *testing.T) {
	v, err := NewVault("01234567890123456789012345678901")
	if err != nil {
		t.Fatal(err)
	}
	ct, err := v.Encrypt("secret-cookie-123")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(ct, "v2:") {
		t.Fatalf("expected v2: prefix, got %q", ct)
	}
	pt, err := v.Decrypt(ct)
	if err != nil || pt != "secret-cookie-123" {
		t.Fatalf("decrypt mismatch: %q %v", pt, err)
	}
	if _, err := v.Decrypt("v1:legacy"); err == nil {
		t.Fatal("expected legacy format rejection")
	}
	tampered := ct[:len(ct)-2] + "AA"
	if _, err := v.Decrypt(tampered); err == nil {
		t.Fatal("expected tampered ciphertext rejection")
	}
}

func TestLoadSecurityConfigFailsClosed(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("APP_SECRET_KEY", "short")
	t.Setenv("ADMIN_USERNAMES", "25251004148")
	if _, err := LoadSecurityConfig(); err == nil {
		t.Fatal("expected failure on short secret in production")
	}
	t.Setenv("APP_SECRET_KEY", strings.Repeat("x", 32))
	t.Setenv("ADMIN_USERNAMES", "")
	if _, err := LoadSecurityConfig(); err == nil {
		t.Fatal("expected failure on missing ADMIN_USERNAMES in production")
	}
	t.Setenv("ADMIN_USERNAMES", "25251004148")
	if _, err := LoadSecurityConfig(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestVerifiedIdentityBlocksAdminTakeoverAndPreservesInvite(t *testing.T) {
	st := memory.New()
	v, _ := NewVault(strings.Repeat("k", 32))
	cfg := SecurityConfig{Env: "test", SecretKey: strings.Repeat("k", 32), Admins: map[string]bool{"admin01": true}, InviteRequired: true, CookiePath: "/"}
	svc := NewService(st, v, cfg)
	_ = st.CreateInviteCode(context.Background(), store.InviteCode{Code: "ONCE", MaxUses: 1, CreatedAt: 1})

	portal := &fakePortal{
		valid:    map[string]bool{"attacker-ck": true},
		profiles: map[string]struct{ id, name string }{"attacker-ck": {id: "student99", name: "Alice"}},
	}

	// Spoofing admin01 with student99's cookie MUST fail and NOT burn invite ONCE.
	_, _, err := svc.LoginWithVerifiedCookie(context.Background(), portal, "admin01", "attacker-ck", "", "ONCE", 100)
	if !errors.Is(err, ErrIdentityMismatch) {
		t.Fatalf("expected ErrIdentityMismatch, got %v", err)
	}
	invites, _ := st.ListInviteCodes(context.Background())
	if invites[0].UsedCount != 0 {
		t.Fatalf("invite was burned on rejected login: %+v", invites[0])
	}

	// Legitimate login succeeds and consumes ONCE.
	u, tok, err := svc.LoginWithVerifiedCookie(context.Background(), portal, "student99", "attacker-ck", "pw", "ONCE", 101)
	if err != nil || u.Username != "student99" || u.Role != "user" || tok == "" {
		t.Fatalf("legit login failed: u=%+v err=%v", u, err)
	}
	invites, _ = st.ListInviteCodes(context.Background())
	if invites[0].UsedCount != 1 {
		t.Fatalf("expected invite consumed once, got %+v", invites[0])
	}
}

func TestSessionCoordinatorIsolatesCallerCancel(t *testing.T) {
	st := memory.New()
	bus := realtime.NewMemory()
	v, _ := NewVault(strings.Repeat("k", 32))
	u, _, _ := st.EnrollOrGetUser(context.Background(), "s1", "S1", "user", "", false, false, 1)
	ckEnc, _ := v.Encrypt("ck1")
	_ = st.UpsertJwxtAccount(context.Background(), store.JwxtAccount{
		UserID: u.ID, StudentNo: "s1", SessionCookieCiphertext: ckEnc, Status: store.JwxtActive, UpdatedAt: 1,
	})

	started := make(chan struct{})
	release := make(chan struct{})
	portal := &fakePortal{
		verifyFn: func(ctx context.Context, cookie string) error {
			select {
			case <-started:
			default:
				close(started)
			}
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	}
	coord := NewSessionCoordinator(st, v, portal, bus)

	ctxA, cancelA := context.WithCancel(context.Background())
	errA := make(chan error, 1)
	errB := make(chan error, 1)
	go func() { _, e := coord.Ensure(ctxA, u.ID); errA <- e }()
	<-started
	go func() { _, e := coord.Ensure(context.Background(), u.ID); errB <- e }()
	time.Sleep(20 * time.Millisecond)

	// Cancelling caller A MUST NOT cancel caller B's coalesced verification.
	cancelA()
	if e := <-errA; !errors.Is(e, context.Canceled) {
		t.Fatalf("caller A expected Canceled, got %v", e)
	}
	close(release)
	if e := <-errB; e != nil {
		t.Fatalf("caller B failed due to caller A cancel: %v", e)
	}
	if portal.calls.Load() != 1 {
		t.Fatalf("expected singleflight coalescing (1 call), got %d", portal.calls.Load())
	}
}

func TestKickUserBlocksZombieSessionCheck(t *testing.T) {
	st := memory.New()
	ctx := context.Background()
	u, _, _ := st.EnrollOrGetUser(ctx, "stu-kick", "K", "user", "", false, false, 1)
	_ = st.UpsertJwxtAccount(ctx, store.JwxtAccount{UserID: u.ID, StudentNo: "stu-kick", SessionCookieCiphertext: "c1", Status: store.JwxtActive, UpdatedAt: 1})
	acc, _ := st.GetJwxtAccount(ctx, u.ID)
	if _, err := st.KickUser(ctx, u.ID, 2); err != nil {
		t.Fatal(err)
	}
	updated, err := st.SaveSessionCheck(ctx, *acc, "c1", store.JwxtActive, "", 3)
	if err != nil {
		t.Fatal(err)
	}
	if updated {
		t.Fatal("kicked user MUST NOT accept stale SaveSessionCheck heartbeat")
	}
}
