package curriculum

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
	db        *mongo.Database
	templates *mongo.Collection
	bindings  *mongo.Collection
	snapshots *mongo.Collection
}

func NewMongoStore(ctx context.Context, db *mongo.Database) (*MongoStore, error) {
	s := &MongoStore{
		db:        db,
		templates: db.Collection("curriculum_templates"),
		bindings:  db.Collection("user_curriculum_bindings"),
		snapshots: db.Collection("academic_progress_snapshots"),
	}
	if err := s.ensureIndexes(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *MongoStore) ensureIndexes(ctx context.Context) error {
	idxCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if _, err := s.templates.Indexes().CreateMany(idxCtx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "template_id", Value: 1}}, Options: options.Index().SetUnique(true)},
		{Keys: bson.D{{Key: "content_sha256", Value: 1}}, Options: options.Index().SetUnique(true)},
	}); err != nil {
		return err
	}
	if _, err := s.bindings.Indexes().CreateOne(idxCtx, mongo.IndexModel{
		Keys:    bson.D{{Key: "user_id", Value: 1}},
		Options: options.Index().SetUnique(true),
	}); err != nil {
		return err
	}
	_, err := s.snapshots.Indexes().CreateMany(idxCtx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "snapshot_id", Value: 1}}, Options: options.Index().SetUnique(true)},
		{Keys: bson.D{{Key: "user_id", Value: 1}, {Key: "fetched_at", Value: -1}}},
	})
	return err
}

func (s *MongoStore) GetTemplateByHash(ctx context.Context, sha256Hex string) (*TemplateDoc, error) {
	opCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var doc TemplateDoc
	err := s.templates.FindOne(opCtx, bson.M{"content_sha256": sha256Hex}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

func (s *MongoStore) GetTemplateByID(ctx context.Context, templateID string) (*TemplateDoc, error) {
	opCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var doc TemplateDoc
	err := s.templates.FindOne(opCtx, bson.M{"template_id": templateID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

func (s *MongoStore) UpsertTemplate(ctx context.Context, doc TemplateDoc) error {
	opCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := s.templates.ReplaceOne(opCtx, bson.M{"content_sha256": doc.ContentSHA256}, doc, options.Replace().SetUpsert(true))
	return err
}

func (s *MongoStore) GetBinding(ctx context.Context, userID string) (*UserBindingDoc, error) {
	opCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var doc UserBindingDoc
	err := s.bindings.FindOne(opCtx, bson.M{"user_id": userID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

func (s *MongoStore) UpsertBinding(ctx context.Context, doc UserBindingDoc) error {
	opCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, err := s.bindings.ReplaceOne(opCtx, bson.M{"user_id": doc.UserID}, doc, options.Replace().SetUpsert(true))
	return err
}

func (s *MongoStore) GetLatestSnapshot(ctx context.Context, userID string) (*ProgressSnapshotDoc, error) {
	opCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var doc ProgressSnapshotDoc
	err := s.snapshots.FindOne(opCtx, bson.M{"user_id": userID}, options.FindOne().SetSort(bson.D{{Key: "fetched_at", Value: -1}})).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

func (s *MongoStore) ListSnapshots(ctx context.Context, userID string, limit int) ([]ProgressSnapshotDoc, error) {
	if limit <= 0 || limit > 50 {
		limit = 12
	}
	opCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cur, err := s.snapshots.Find(opCtx, bson.M{"user_id": userID}, options.Find().SetSort(bson.D{{Key: "fetched_at", Value: -1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	defer cur.Close(opCtx)
	var out []ProgressSnapshotDoc
	if err := cur.All(opCtx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *MongoStore) InsertSnapshot(ctx context.Context, doc ProgressSnapshotDoc) error {
	opCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := s.snapshots.InsertOne(opCtx, doc)
	return err
}

func (s *MongoStore) TouchSnapshotChecked(ctx context.Context, snapshotID string, checkedAtMs int64) error {
	opCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, err := s.snapshots.UpdateOne(opCtx, bson.M{"snapshot_id": snapshotID}, bson.M{"$set": bson.M{"last_checked_at": checkedAtMs}})
	return err
}

func (s *MongoStore) ListAllTemplates(ctx context.Context) ([]TemplateDoc, error) {
	opCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cur, err := s.templates.Find(opCtx, bson.M{}, options.Find().SetSort(bson.D{{Key: "updated_at", Value: -1}}).SetProjection(bson.M{"raw_html_gzip": 0}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(opCtx)
	var out []TemplateDoc
	if err := cur.All(opCtx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *MongoStore) DeleteTemplateByID(ctx context.Context, templateID string) (int, error) {
	opCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, err := s.bindings.DeleteMany(opCtx, bson.M{"template_id": templateID})
	if err != nil {
		return 0, err
	}
	_, err = s.templates.DeleteOne(opCtx, bson.M{"template_id": templateID})
	return int(res.DeletedCount), err
}

func (s *MongoStore) ListAllBindings(ctx context.Context) ([]UserBindingDoc, error) {
	opCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cur, err := s.bindings.Find(opCtx, bson.M{})
	if err != nil {
		return nil, err
	}
	defer cur.Close(opCtx)
	var out []UserBindingDoc
	if err := cur.All(opCtx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *MongoStore) CountSnapshotsTotal(ctx context.Context) (int, error) {
	opCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	n, err := s.snapshots.CountDocuments(opCtx, bson.M{})
	return int(n), err
}

func (s *MongoStore) Ping(ctx context.Context) error {
	opCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return s.db.Client().Ping(opCtx, nil)
}
