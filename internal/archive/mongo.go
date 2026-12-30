package archive

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var _ Archive = (*MongoArchive)(nil)

type MongoArchive struct {
	client   *mongo.Client
	db       *mongo.Database
	dossiers *mongo.Collection
	seats    *mongo.Collection
	catalogs *mongo.Collection
}

func OpenMongo(ctx context.Context, uri, dbName string) (*MongoArchive, error) {
	opts := options.Client().
		ApplyURI(uri).
		SetConnectTimeout(3 * time.Second).
		SetServerSelectionTimeout(3 * time.Second)
	client, err := mongo.Connect(opts)
	if err != nil {
		return nil, fmt.Errorf("connect mongo: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx, nil); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, fmt.Errorf("ping mongo: %w", err)
	}
	db := client.Database(dbName)
	m := &MongoArchive{
		client:   client,
		db:       db,
		dossiers: db.Collection("job_audit_archives"),
		seats:    db.Collection("seat_observations"),
		catalogs: db.Collection("catalog_snapshots"),
	}
	if err := m.ensureIndexes(ctx); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, err
	}
	return m, nil
}

func (m *MongoArchive) ensureIndexes(ctx context.Context) error {
	idxCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err := m.dossiers.Indexes().CreateOne(idxCtx, mongo.IndexModel{
		Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "job_id", Value: 1}},
		Options: options.Index().SetUnique(true),
	}); err != nil {
		return err
	}
	if _, err := m.seats.Indexes().CreateOne(idxCtx, mongo.IndexModel{
		Keys: bson.D{{Key: "class_id", Value: 1}, {Key: "observed_at", Value: -1}},
	}); err != nil {
		return err
	}
	if _, err := m.seats.Indexes().CreateOne(idxCtx, mongo.IndexModel{
		Keys: bson.D{{Key: "outbox_id", Value: 1}},
		Options: options.Index().SetUnique(true).SetPartialFilterExpression(bson.M{
			"outbox_id": bson.M{"$gt": 0},
		}),
	}); err != nil {
		return err
	}
	if _, err := m.catalogs.Indexes().CreateOne(idxCtx, mongo.IndexModel{
		Keys: bson.D{{Key: "outbox_id", Value: 1}},
		Options: options.Index().SetUnique(true).SetPartialFilterExpression(bson.M{
			"outbox_id": bson.M{"$gt": 0},
		}),
	}); err != nil {
		return err
	}
	_, err := m.catalogs.Indexes().CreateOne(idxCtx, mongo.IndexModel{
		Keys: bson.D{{Key: "synced_at", Value: -1}},
	})
	return err
}

func (m *MongoArchive) UpsertJobDossier(ctx context.Context, doc JobDossier) error {
	opCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	// Ignore stale out-of-order writes whose archived_at is older than the stored dossier.
	var existing JobDossier
	err := m.dossiers.FindOne(opCtx, bson.M{"user_id": doc.UserID, "job_id": doc.JobID}).Decode(&existing)
	if err == nil && doc.ArchivedAt < existing.ArchivedAt {
		return nil
	}
	_, err = m.dossiers.ReplaceOne(
		opCtx,
		bson.M{"user_id": doc.UserID, "job_id": doc.JobID},
		doc,
		options.Replace().SetUpsert(true),
	)
	return err
}

func (m *MongoArchive) InsertSeatObservation(ctx context.Context, doc SeatObservation) error {
	opCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if doc.OutboxID > 0 {
		_, err := m.seats.ReplaceOne(
			opCtx,
			bson.M{"outbox_id": doc.OutboxID},
			doc,
			options.Replace().SetUpsert(true),
		)
		return err
	}
	_, err := m.seats.InsertOne(opCtx, doc)
	return err
}

func (m *MongoArchive) InsertCatalogSnapshot(ctx context.Context, doc CatalogSnapshot) error {
	opCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if doc.OutboxID > 0 {
		_, err := m.catalogs.ReplaceOne(
			opCtx,
			bson.M{"outbox_id": doc.OutboxID},
			doc,
			options.Replace().SetUpsert(true),
		)
		return err
	}
	_, err := m.catalogs.InsertOne(opCtx, doc)
	return err
}

func (m *MongoArchive) GetJobDossier(ctx context.Context, userID, jobID string) (*JobDossier, error) {
	opCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var doc JobDossier
	err := m.dossiers.FindOne(opCtx, bson.M{"user_id": userID, "job_id": jobID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

func (m *MongoArchive) ListSeatObservations(ctx context.Context, classID string, limit int) ([]SeatObservation, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	opCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cur, err := m.seats.Find(
		opCtx,
		bson.M{"class_id": classID},
		options.Find().SetSort(bson.D{{Key: "observed_at", Value: -1}}).SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer cur.Close(opCtx)
	out := []SeatObservation{}
	if err := cur.All(opCtx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (m *MongoArchive) Ping(ctx context.Context) error {
	opCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return m.client.Ping(opCtx, nil)
}

// DB exposes the shared MongoDB database handle for co-located stores (reputation vault, curriculum cache)
// so the control plane maintains a single connection pool.
func (m *MongoArchive) DB() *mongo.Database {
	return m.db
}

func (m *MongoArchive) Close(ctx context.Context) error {
	return m.client.Disconnect(ctx)
}
