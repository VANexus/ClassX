package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"socl-x/internal/archive"
	"socl-x/internal/auth"
	"socl-x/internal/clock"
	"socl-x/internal/curriculum"
	"socl-x/internal/engineclient"
	"socl-x/internal/jwxt"
	"socl-x/internal/oms"
	"socl-x/internal/realtime"
	"socl-x/internal/reputation"
	"socl-x/internal/server"
	"socl-x/internal/store/pg"
)

func env(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	secCfg, err := auth.LoadSecurityConfig()
	if err != nil {
		log.Fatalf("security config error: %v", err)
	}
	vault, err := auth.NewVault(secCfg.SecretKey)
	if err != nil {
		log.Fatalf("vault init error: %v", err)
	}

	pgDSN := os.Getenv("POSTGRES_DSN")
	if pgDSN == "" {
		log.Fatal("POSTGRES_DSN is required")
	}
	st, err := pg.Open(ctx, pgDSN)
	if err != nil {
		log.Fatalf("postgres init: %v", err)
	}
	defer st.Close()

	redisAddr := env("REDIS_ADDR", "127.0.0.1:6379")
	bus, err := realtime.NewRedis(ctx, redisAddr, os.Getenv("REDIS_PASSWORD"))
	if err != nil {
		log.Fatalf("redis init: %v", err)
	}
	defer func() { _ = bus.Close() }()

	// MongoDB is strictly asynchronous; warn instead of crashing if temporarily unreachable.
	var arch archive.Archive
	var mongoArch *archive.MongoArchive
	if mongoURI := os.Getenv("MONGO_URI"); mongoURI != "" {
		m, mErr := archive.OpenMongo(ctx, mongoURI, env("MONGO_DB", "soclx_archive"))
		if mErr != nil {
			log.Printf("WARNING: mongo unavailable at startup (running degraded): %v", mErr)
		} else {
			arch = m
			mongoArch = m
			defer func() {
				c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				_ = m.Close(c)
			}()
		}
	}

	clk := clock.RealClock{}
	jwxtClient := jwxt.NewClient(env("JWXT_BASE", "http://202.116.48.83/jsxsd"))
	portalAdapter := server.JwxPortalAdapter{Client: jwxtClient}
	engClient := engineclient.New(env("ENGINE_SOCK", "/run/socl-engine/socl-engine.sock"), bus)
	authSvc := auth.NewService(st, vault, secCfg)
	sessions := auth.NewSessionCoordinator(st, vault, portalAdapter, bus)
	omsMgr := oms.NewManager(st, oms.JWXTAdapter{Client: jwxtClient}, engClient, sessions, bus, clk)

	// Recover pre-dispatch and dispatched orphans BEFORE serving HTTP traffic.
	if err := omsMgr.RecoverOrphans(ctx); err != nil {
		log.Printf("WARNING: orphan recovery error: %v", err)
	}

	srv := server.New(
		st,
		authSvc,
		vault,
		jwxtClient,
		engClient,
		omsMgr,
		bus,
		arch,
		clk,
		env("SAMPLE_CSV", "recon/courses-all.csv"),
	)

	// Encrypted reputation vault (independent optional master key, HKDF-isolated fallback).
	repSecret := env("REPUTATION_MASTER_KEY", secCfg.SecretKey)
	if repCipher, cErr := reputation.NewCipher(repSecret); cErr == nil && mongoArch != nil {
		if repStore, rErr := reputation.NewMongoStore(ctx, mongoArch.DB()); rErr == nil {
			repSvc := reputation.NewService(repStore, repCipher)
			if lErr := repSvc.Reload(ctx); lErr != nil {
				log.Printf("WARNING: reputation vault reload failed (running degraded): %v", lErr)
			}
			srv.SetReputation(repSvc)
		} else {
			log.Printf("WARNING: reputation store init failed (running degraded): %v", rErr)
		}
	}

	// Curriculum plan & academic progress snapshot cache (content-addressed templates, 7d progress TTL).
	if mongoArch != nil {
		if currStore, curErr := curriculum.NewMongoStore(ctx, mongoArch.DB()); curErr == nil {
			currSvc := curriculum.NewService(currStore, bus, jwxtClient, os.Getenv("JWXT_XYJDCX_PATH"))
			srv.SetCurriculum(currSvc)
		} else {
			log.Printf("WARNING: curriculum store init failed (running degraded): %v", curErr)
		}
	}

	var wg sync.WaitGroup
	wg.Go(func() { omsMgr.Run(ctx) })
	wg.Go(func() { sessions.Run(ctx) })
	wg.Go(func() { srv.RunRoundSync(ctx) })
	if arch != nil {
		outbox := archive.NewOutboxWorker(st, arch)
		wg.Go(func() { outbox.Run(ctx) })
	}

	addr := env("LISTEN_ADDR", ":8080")
	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("socl-control listening on %s (env=%s)", addr, secCfg.Env)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdownCtx)
	wg.Wait()
}
