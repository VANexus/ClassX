package reputation

import (
	"context"
	"sort"
	"sync"
)

var _ Store = (*MemoryStore)(nil)

type MemoryStore struct {
	mu      sync.Mutex
	entries map[string]EncryptedEntryDoc
	aliases map[string]EncryptedAliasDoc
	audits  []EncryptedAuditDoc
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		entries: make(map[string]EncryptedEntryDoc),
		aliases: make(map[string]EncryptedAliasDoc),
	}
}

func (m *MemoryStore) ListAllEncryptedEntries(_ context.Context) ([]EncryptedEntryDoc, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]EncryptedEntryDoc, 0, len(m.entries))
	for _, doc := range m.entries {
		if doc.Status != StatusDeleted {
			out = append(out, doc)
		}
	}
	return out, nil
}

func (m *MemoryStore) GetEncryptedEntry(_ context.Context, entryID string) (*EncryptedEntryDoc, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	doc, ok := m.entries[entryID]
	if !ok {
		return nil, nil
	}
	cp := doc
	return &cp, nil
}

func (m *MemoryStore) UpsertEncryptedEntry(_ context.Context, doc EncryptedEntryDoc) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries[doc.EntryID] = doc
	return nil
}

func (m *MemoryStore) BulkUpsertEncryptedEntries(_ context.Context, docs []EncryptedEntryDoc) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, doc := range docs {
		m.entries[doc.EntryID] = doc
	}
	return nil
}

func (m *MemoryStore) ListEncryptedAliases(_ context.Context) ([]EncryptedAliasDoc, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]EncryptedAliasDoc, 0, len(m.aliases))
	for _, doc := range m.aliases {
		out = append(out, doc)
	}
	return out, nil
}

func (m *MemoryStore) UpsertEncryptedAlias(_ context.Context, doc EncryptedAliasDoc) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, existing := range m.aliases {
		if existing.Kind == doc.Kind && existing.FromHMAC == doc.FromHMAC && id != doc.AliasID {
			delete(m.aliases, id)
		}
	}
	m.aliases[doc.AliasID] = doc
	return nil
}

func (m *MemoryStore) DeleteEncryptedAlias(_ context.Context, aliasID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.aliases, aliasID)
	return nil
}

func (m *MemoryStore) AppendEncryptedAudit(_ context.Context, doc EncryptedAuditDoc) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.audits = append(m.audits, doc)
	return nil
}

func (m *MemoryStore) ListEncryptedAudits(_ context.Context, limit int) ([]EncryptedAuditDoc, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	out := make([]EncryptedAuditDoc, len(m.audits))
	copy(out, m.audits)
	sort.Slice(out, func(i, j int) bool { return out[i].AtMS > out[j].AtMS })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *MemoryStore) Ping(context.Context) error { return nil }
