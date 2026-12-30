package archive

import (
	"context"
	"sync"
)

var _ Archive = (*MemoryArchive)(nil)

type MemoryArchive struct {
	mu       sync.Mutex
	dossiers map[string]JobDossier
	seats    []SeatObservation
	catalogs []CatalogSnapshot
}

func NewMemory() *MemoryArchive {
	return &MemoryArchive{
		dossiers: make(map[string]JobDossier),
	}
}

func (m *MemoryArchive) UpsertJobDossier(_ context.Context, doc JobDossier) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := doc.UserID + ":" + doc.JobID
	if prev, ok := m.dossiers[key]; ok && doc.ArchivedAt < prev.ArchivedAt {
		return nil
	}
	m.dossiers[key] = doc
	return nil
}

func (m *MemoryArchive) InsertSeatObservation(_ context.Context, doc SeatObservation) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if doc.OutboxID > 0 {
		for i := range m.seats {
			if m.seats[i].OutboxID == doc.OutboxID {
				m.seats[i] = doc
				return nil
			}
		}
	}
	m.seats = append(m.seats, doc)
	return nil
}

func (m *MemoryArchive) InsertCatalogSnapshot(_ context.Context, doc CatalogSnapshot) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if doc.OutboxID > 0 {
		for i := range m.catalogs {
			if m.catalogs[i].OutboxID == doc.OutboxID {
				m.catalogs[i] = doc
				return nil
			}
		}
	}
	m.catalogs = append(m.catalogs, doc)
	return nil
}

func (m *MemoryArchive) GetJobDossier(_ context.Context, userID, jobID string) (*JobDossier, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.dossiers[userID+":"+jobID]
	if !ok {
		return nil, nil
	}
	return &d, nil
}

func (m *MemoryArchive) ListSeatObservations(_ context.Context, classID string, limit int) ([]SeatObservation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if limit <= 0 {
		limit = 50
	}
	var out []SeatObservation
	for i := len(m.seats) - 1; i >= 0 && len(out) < limit; i-- {
		if m.seats[i].ClassID == classID {
			out = append(out, m.seats[i])
		}
	}
	return out, nil
}

func (m *MemoryArchive) Ping(context.Context) error  { return nil }
func (m *MemoryArchive) Close(context.Context) error { return nil }
