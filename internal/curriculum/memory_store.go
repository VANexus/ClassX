package curriculum

import (
	"context"
	"sort"
	"sync"
)

var _ Store = (*MemoryStore)(nil)

type MemoryStore struct {
	mu          sync.Mutex
	templates   map[string]TemplateDoc
	byID        map[string]string
	bindings    map[string]UserBindingDoc
	snapshots   map[string][]ProgressSnapshotDoc
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		templates: make(map[string]TemplateDoc),
		byID:      make(map[string]string),
		bindings:  make(map[string]UserBindingDoc),
		snapshots: make(map[string][]ProgressSnapshotDoc),
	}
}

func (m *MemoryStore) GetTemplateByHash(_ context.Context, sha256Hex string) (*TemplateDoc, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.templates[sha256Hex]
	if !ok {
		return nil, nil
	}
	cp := d
	return &cp, nil
}

func (m *MemoryStore) GetTemplateByID(_ context.Context, templateID string) (*TemplateDoc, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	hash, ok := m.byID[templateID]
	if !ok {
		return nil, nil
	}
	d := m.templates[hash]
	cp := d
	return &cp, nil
}

func (m *MemoryStore) UpsertTemplate(_ context.Context, doc TemplateDoc) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.templates[doc.ContentSHA256] = doc
	m.byID[doc.TemplateID] = doc.ContentSHA256
	return nil
}

func (m *MemoryStore) GetBinding(_ context.Context, userID string) (*UserBindingDoc, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.bindings[userID]
	if !ok {
		return nil, nil
	}
	cp := d
	return &cp, nil
}

func (m *MemoryStore) UpsertBinding(_ context.Context, doc UserBindingDoc) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.bindings[doc.UserID] = doc
	return nil
}

func (m *MemoryStore) GetLatestSnapshot(_ context.Context, userID string) (*ProgressSnapshotDoc, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := m.snapshots[userID]
	if len(list) == 0 {
		return nil, nil
	}
	cp := list[len(list)-1]
	return &cp, nil
}

func (m *MemoryStore) ListSnapshots(_ context.Context, userID string, limit int) ([]ProgressSnapshotDoc, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	src := m.snapshots[userID]
	out := make([]ProgressSnapshotDoc, len(src))
	copy(out, src)
	sort.Slice(out, func(i, j int) bool { return out[i].FetchedAt > out[j].FetchedAt })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *MemoryStore) InsertSnapshot(_ context.Context, doc ProgressSnapshotDoc) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.snapshots[doc.UserID] = append(m.snapshots[doc.UserID], doc)
	return nil
}

func (m *MemoryStore) TouchSnapshotChecked(_ context.Context, snapshotID string, checkedAtMs int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for uid, list := range m.snapshots {
		for i := range list {
			if list[i].SnapshotID == snapshotID {
				list[i].LastCheckedAt = checkedAtMs
				m.snapshots[uid] = list
				return nil
			}
		}
	}
	return nil
}

func (m *MemoryStore) ListAllTemplates(_ context.Context) ([]TemplateDoc, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]TemplateDoc, 0, len(m.templates))
	for _, t := range m.templates {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out, nil
}

func (m *MemoryStore) DeleteTemplateByID(_ context.Context, templateID string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	removed := 0
	for uid, b := range m.bindings {
		if b.TemplateID == templateID {
			delete(m.bindings, uid)
			removed++
		}
	}
	if h, ok := m.byID[templateID]; ok {
		delete(m.templates, h)
		delete(m.byID, templateID)
	}
	return removed, nil
}

func (m *MemoryStore) ListAllBindings(_ context.Context) ([]UserBindingDoc, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]UserBindingDoc, 0, len(m.bindings))
	for _, b := range m.bindings {
		out = append(out, b)
	}
	return out, nil
}

func (m *MemoryStore) CountSnapshotsTotal(_ context.Context) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, list := range m.snapshots {
		n += len(list)
	}
	return n, nil
}

func (m *MemoryStore) Ping(context.Context) error { return nil }
