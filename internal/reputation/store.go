package reputation

import "context"

// Store persists ONLY encrypted reputation documents and blind indexes.
type Store interface {
	ListAllEncryptedEntries(ctx context.Context) ([]EncryptedEntryDoc, error)
	GetEncryptedEntry(ctx context.Context, entryID string) (*EncryptedEntryDoc, error)
	UpsertEncryptedEntry(ctx context.Context, doc EncryptedEntryDoc) error
	BulkUpsertEncryptedEntries(ctx context.Context, docs []EncryptedEntryDoc) error

	ListEncryptedAliases(ctx context.Context) ([]EncryptedAliasDoc, error)
	UpsertEncryptedAlias(ctx context.Context, doc EncryptedAliasDoc) error
	DeleteEncryptedAlias(ctx context.Context, aliasID string) error

	AppendEncryptedAudit(ctx context.Context, doc EncryptedAuditDoc) error
	ListEncryptedAudits(ctx context.Context, limit int) ([]EncryptedAuditDoc, error)

	Ping(ctx context.Context) error
}
