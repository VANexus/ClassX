# ADR-0003: Verified JWXT Identity Binding and Fail-Closed Security Config

- **Status**: Accepted
- **Date**: 2026-12-29

## Context

Previously, `POST /api/auth/jwxt-session` trusted caller-supplied `studentNo` over `FetchStudentProfile(cookie)`, allowing any valid campus session to impersonate an administrator. Default fallbacks hardcoded `APP_SECRET_KEY` and `ADMIN_USERNAMES="25251004148"`, free local registration allowed pre-registering the admin username, `skipVerify: true` allowed unverified cookies into global round probing, and empty `studentNo` imports wiped stored credentials.

## Decision

1. Remove unverified local password registration (`/api/auth/register` and `/api/auth/login` password bypass) and `skipVerify`. Every student identity derives exclusively from a live verified `PortalClient.FetchStudentProfile(ctx, cookie)` result. Any caller-supplied `studentNo` must match the verified profile exactly (and match `user.Username` on bind).
2. Fail closed at startup when `APP_ENV != "development"` if `len(APP_SECRET_KEY) < 32` or `ADMIN_USERNAMES` is empty. Derive AES-256-GCM vault keys via HKDF-SHA256 with versioned prefix `v2:`. Hash session tokens with SHA-256 before storing in PostgreSQL.
3. Restrict global `RoundWindow` background probing strictly to active administrator sessions.
4. Keep `internal/jwxt/auto_login.go` untouched as an isolated adapter behind `PortalClient`; never weaken captcha boundaries or add bypass mechanisms.
5. Enforce `http.MaxBytesReader(1<<20)`, Redis sliding/fixed window rate limits on auth endpoints, and immediate SSE stream termination on `KickUser`.

## Consequences

- Cross-tenant takeover via mismatched `studentNo`/`JSESSIONID`, admin pre-registration, and accidental credential wiping are structurally impossible.
- Production deployments must explicitly provide `APP_SECRET_KEY` (>=32 chars) and `ADMIN_USERNAMES` via environment variables.
