package reputation

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var _ Store = (*MongoStore)(nil)

type MongoStore struct {
	db      *mongo.Database
	entries *mongo.Collection
	aliases *mongo.Collection
	audits  *mongo.Collection
}

func NewMongoStore(ctx context.Context, db *mongo.Database) (*MongoStore, error) {
	s := &MongoStore{
		db:      db,
		entries: db.Collection("reputation_entries"),
		aliases: db.Collection("reputation_aliases"),
		audits:  db.Collection("reputation_audit_logs"),
	}
	if err := s.ensureIndexes(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *MongoStore) ensureIndexes(ctx context.Context) error {
	idxCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if _, err := s.entries.Indexes().CreateMany(idxCtx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "entry_id", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{{Key: "pair_hmac", Value: 1}},
			Options: options.Index().SetUnique(true).SetPartialFilterExpression(bson.M{
				"status": bson.M{"$in": []string{StatusActive, StatusHidden}},
			}),
		},
		{
			Keys: bson.D{{Key: "course_hmac", Value: 1}},
		},
		{
			Keys: bson.D{{Key: "teacher_hmacs", Value: 1}},
		},
	}); err != nil {
		return err
	}

	if _, err := s.aliases.Indexes().CreateMany(idxCtx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "alias_id", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys:    bson.D{{Key: "kind", Value: 1}, {Key: "from_hmac", Value: 1}},
			Options: options.Index().SetUnique(true),
		},
	}); err != nil {
		return err
	}

	_, err := s.audits.Indexes().CreateOne(idxCtx, mongo.IndexModel{
		Keys: bson.D{{Key: "at_ms", Value: -1}},
	})
	return err
}

func (s *MongoStore) ListAllEncryptedEntries(ctx context.Context) ([]EncryptedEntryDoc, error) {
	opCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cur, err := s.entries.Find(opCtx, bson.M{"status": bson.M{"$ne": StatusDeleted}})
	if err != nil {
		return nil, err
	}
	defer cur.Close(opCtx)
	var out []EncryptedEntryDoc
	if err := cur.All(opCtx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *MongoStore) GetEncryptedEntry(ctx context.Context, entryID string) (*EncryptedEntryDoc, error) {
	opCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var doc EncryptedEntryDoc
	err := s.entries.FindOne(opCtx, bson.M{"entry_id": entryID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

func (s *MongoStore) UpsertEncryptedEntry(ctx context.Context, doc EncryptedEntryDoc) error {
	opCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, err := s.entries.ReplaceOne(opCtx, bson.M{"entry_id": doc.EntryID}, doc, options.Replace().SetUpsert(true))
	return err
}

func (s *MongoStore) BulkUpsertEncryptedEntries(ctx context.Context, docs []EncryptedEntryDoc) error {
	if len(docs) == 0 {
		return nil
	}
	const chunkSize = 250
	for start := 0; start < len(docs); start += chunkSize {
		end := min(start+chunkSize, len(docs))
		models := make([]mongo.WriteModel, 0, end-start)
		for _, doc := range docs[start:end] {
			models = append(models, mongo.NewReplaceOneModel().
				SetFilter(bson.M{"entry_id": doc.EntryID}).
				SetReplacement(doc).
				SetUpsert(true))
		}
		opCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		_, err := s.entries.BulkWrite(opCtx, models, options.BulkWrite().SetOrdered(false))
		cancel()
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *MongoStore) ListEncryptedAliases(ctx context.Context) ([]EncryptedAliasDoc, error) {
	opCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cur, err := s.aliases.Find(opCtx, bson.M{})
	if err != nil {
		return nil, err
	}
	defer cur.Close(opCtx)
	var out []EncryptedAliasDoc
	if err := cur.All(opCtx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *MongoStore) UpsertEncryptedAlias(ctx context.Context, doc EncryptedAliasDoc) error {
	opCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, err := s.aliases.ReplaceOne(
		opCtx,
		bson.M{"kind": doc.Kind, "from_hmac": doc.FromHMAC},
		doc,
		options.Replace().SetUpsert(true),
	)
	return err
}

func (s *MongoStore) DeleteEncryptedAlias(ctx context.Context, aliasID string) error {
	opCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, err := s.aliases.DeleteOne(opCtx, bson.M{"alias_id": aliasID})
	return err
}

func (s *MongoStore) AppendEncryptedAudit(ctx context.Context, doc EncryptedAuditDoc) error {
	opCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, err := s.audits.InsertOne(opCtx, doc)
	return err
}

func (s *MongoStore) ListEncryptedAudits(ctx context.Context, limit int) ([]EncryptedAuditDoc, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	opCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cur, err := s.audits.Find(opCtx, bson.M{}, options.Find().SetSort(bson.D{{Key: "at_ms", Value: -1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	defer cur.Close(opCtx)
	var out []EncryptedAuditDoc
	if err := cur.All(opCtx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *MongoStore) Ping(ctx context.Context) error {
	opCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return s.db.Client().Ping(opCtx, nil)
}
