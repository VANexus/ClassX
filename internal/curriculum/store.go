package curriculum

import "context"

type Store interface {
	GetTemplateByHash(ctx context.Context, sha256Hex string) (*TemplateDoc, error)
	GetTemplateByID(ctx context.Context, templateID string) (*TemplateDoc, error)
	UpsertTemplate(ctx context.Context, doc TemplateDoc) error

	GetBinding(ctx context.Context, userID string) (*UserBindingDoc, error)
	UpsertBinding(ctx context.Context, doc UserBindingDoc) error

	GetLatestSnapshot(ctx context.Context, userID string) (*ProgressSnapshotDoc, error)
	ListSnapshots(ctx context.Context, userID string, limit int) ([]ProgressSnapshotDoc, error)
	InsertSnapshot(ctx context.Context, doc ProgressSnapshotDoc) error
	TouchSnapshotChecked(ctx context.Context, snapshotID string, checkedAtMs int64) error

	ListAllTemplates(ctx context.Context) ([]TemplateDoc, error)
	DeleteTemplateByID(ctx context.Context, templateID string) (int, error)
	ListAllBindings(ctx context.Context) ([]UserBindingDoc, error)
	CountSnapshotsTotal(ctx context.Context) (int, error)

	Ping(ctx context.Context) error
}
