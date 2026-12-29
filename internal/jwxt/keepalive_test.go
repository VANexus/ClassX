package jwxt

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"socl-x/internal/auth"
	"socl-x/internal/store"
	"socl-x/internal/telemetry"
)

func TestHeartbeatRecovery(t *testing.T) {
	ctx := t.Context()
	for _, mode := range []string{"recover", "rejected", "outage", "disabled", "unverified", "concurrent"} {
		t.Run(mode, func(t *testing.T) {
			st, e := store.Open(":memory:")
			if e != nil {
				t.Fatal(e)
			}
			defer st.Close()
			vault := auth.NewVault(rand.Text())
			old, newCookie, pw := rand.Text(), rand.Text(), rand.Text()
			encrypted, _ := vault.Encrypt(old)
			pass, _ := vault.Encrypt(pw)
			if e := st.CreateUser(ctx, store.User{ID: "u", Username: "student", Role: "user", Disabled: mode == "disabled"}); e != nil {
				t.Fatal(e)
			}
			if e := st.UpsertJwxtAccount(ctx, store.JwxtAccount{UserID: "u", StudentNo: "student", Status: "active", SessionCookieCiphertext: encrypted, PasswordCiphertext: pass}); e != nil {
				t.Fatal(e)
			}
			var logins, checks atomic.Int32
			mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case listPath:
					checks.Add(1)
					if mode == "outage" {
						w.WriteHeader(503)
						return
					}
					if ck, err := r.Cookie("JSESSIONID"); err == nil && ck.Value == newCookie && mode != "unverified" {
						fmt.Fprint(w, "选课批次")
						return
					}
					w.WriteHeader(401)
				case "/verifycode.servlet":
					http.SetCookie(w, &http.Cookie{Name: "JSESSIONID", Value: rand.Text()})
					fmt.Fprint(w, strings.Repeat("x", 256))
				case "/xk/LoginToXkLdap":
					n := logins.Add(1)
					if r.FormValue("PASSWORD") != pw {
						t.Error("wrong saved password")
					}
					if mode == "rejected" {
						fmt.Fprint(w, "学号或密码错误")
						return
					}
					if mode == "recover" && n <= 4 {
						fmt.Fprint(w, "验证码错误")
						return
					}
					http.SetCookie(w, &http.Cookie{Name: "JSESSIONID", Value: newCookie})
					w.Header().Set("Location", "/framework/xsMain.jsp")
					w.WriteHeader(302)
				default:
					t.Error("unexpected request")
					w.WriteHeader(404)
				}
			}))
			defer mock.Close()
			c := NewClient(mock.URL)
			c.ocrPython = filepath.Join(t.TempDir(), "mock-recognizer")
			if e := os.WriteFile(c.ocrPython, []byte("#!/bin/sh\ncat >/dev/null\nprintf ABCD\n"), 0700); e != nil {
				t.Fatal(e)
			}
			k := NewKeepAlive(st, vault, c, telemetry.NewHub())
			if mode == "concurrent" {
				var wg sync.WaitGroup
				for range 6 {
					wg.Go(func() {
						cookie, err := k.Ensure(ctx, "u")
						if err != nil || cookie != newCookie {
							t.Error("shared check failed")
						}
					})
				}
				wg.Wait()
				if logins.Load() != 1 {
					t.Fatal("duplicate concurrent logins")
				}
				return
			}
			k.pingAll(ctx)
			a, e := st.GetJwxtAccount(ctx, "u")
			if e != nil {
				t.Fatal(e)
			}
			switch mode {
			case "recover":
				if a.Status != "expired" || logins.Load() != 4 {
					t.Fatal("expected temporary expiry")
				}
				k.pingAll(ctx)
				a, _ = st.GetJwxtAccount(ctx, "u")
				got, _ := vault.Decrypt(a.SessionCookieCiphertext)
				if a.Status != "active" || a.LastError != "" || got != newCookie || logins.Load() != 5 {
					t.Fatal("did not recover on next heartbeat")
				}
			case "rejected":
				k.pingAll(ctx)
				_, err := k.Ensure(ctx, "u")
				if !errors.Is(err, ErrRebind) || logins.Load() != 1 {
					t.Fatal("kept retrying rejected credentials")
				}
			case "outage":
				if logins.Load() != 0 || a.Status != "active" || a.LastVerifiedAt != 0 {
					t.Fatal("outage triggered login or false success")
				}
			case "disabled":
				if checks.Load() != 0 || logins.Load() != 0 {
					t.Fatal("touched disabled account")
				}
			case "unverified":
				if a.Status != "expired" || a.SessionCookieCiphertext != encrypted {
					t.Fatal("persisted unverified cookie")
				}
			}
		})
	}
}
