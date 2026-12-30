package archive

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"socl-x/internal/store"
)

// OutboxWorker asynchronously drains PostgreSQL's archive_outbox into MongoDB with backoff.
type OutboxWorker struct {
	outbox  store.OutboxStore
	archive Archive
}

func NewOutboxWorker(outbox store.OutboxStore, arch Archive) *OutboxWorker {
	return &OutboxWorker{outbox: outbox, archive: arch}
}

func (w *OutboxWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	for {
		w.FlushOnce(ctx, 25)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *OutboxWorker) FlushOnce(ctx context.Context, limit int) int {
	if w.archive == nil || w.outbox == nil {
		return 0
	}
	now := time.Now().UnixMilli()
	entries, err := w.outbox.ClaimOutboxBatch(ctx, limit, now)
	if err != nil || len(entries) == 0 {
		return 0
	}
	processed := 0
	for _, e := range entries {
		if ctx.Err() != nil {
			break
		}
		if err := w.dispatch(ctx, e); err != nil {
			var synErr *json.SyntaxError
			var typeErr *json.UnmarshalTypeError
			if errors.As(err, &synErr) || errors.As(err, &typeErr) {
				log.Printf("outbox dropping poison payload id=%d kind=%s: %v", e.ID, e.Kind, err)
				_ = w.outbox.CompleteOutbox(ctx, e.ID)
				continue
			}
			backoffSec := min(60, 1<<min(e.Attempts, 6))
			next := time.Now().Add(time.Duration(backoffSec) * time.Second).UnixMilli()
			if rErr := w.outbox.RetryOutbox(ctx, e.ID, next); rErr != nil {
				log.Printf("outbox retry update failed id=%d: %v", e.ID, rErr)
			}
			continue
		}
		if err := w.outbox.CompleteOutbox(ctx, e.ID); err != nil {
			log.Printf("outbox complete failed id=%d: %v", e.ID, err)
			continue
		}
		processed++
	}
	return processed
}

func (w *OutboxWorker) dispatch(ctx context.Context, e store.OutboxEntry) error {
	switch e.Kind {
	case "job_dossier":
		var doc JobDossier
		if err := json.Unmarshal(e.Payload, &doc); err != nil {
			return err
		}
		return w.archive.UpsertJobDossier(ctx, doc)
	case "seat_observation":
		var doc SeatObservation
		if err := json.Unmarshal(e.Payload, &doc); err != nil {
			return err
		}
		doc.OutboxID = e.ID
		return w.archive.InsertSeatObservation(ctx, doc)
	case "catalog_snapshot":
		var doc CatalogSnapshot
		if err := json.Unmarshal(e.Payload, &doc); err != nil {
			return err
		}
		doc.OutboxID = e.ID
		return w.archive.InsertCatalogSnapshot(ctx, doc)
	default:
		return nil
	}
}
