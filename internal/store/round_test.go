package store

import (
	"testing"
	"time"
)

func TestOldScheduleAndDraftSafety(t *testing.T) {
	ctx := t.Context()
	s, e := Open(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	gs, e := s.GetGlobalSettings(ctx)
	if e != nil || gs.FireAt != 0 || gs.FireMode != "auto" {
		t.Fatal("non-pending default")
	}
	if e = s.CreateUser(ctx, User{ID: "a", Username: "a", Role: "admin"}); e != nil {
		t.Fatal(e)
	}
	const old = `{"fireAt":1798518600000,"catalogSyncedAt":1798464569581,"leadMs":42}`
	if _, e = s.db.Exec("INSERT INTO system_settings(key,value,updated_at) VALUES('global',?,1798464569581)", old); e != nil {
		t.Fatal(e)
	}
	if e = s.CreateJob(ctx, Job{ID: "d", UserID: "a", FireAt: 1798518600000, Status: "armed"}, nil); e != nil {
		t.Fatal(e)
	}
	if e = s.migrateSchedule(); e != nil {
		t.Fatal(e)
	}
	gs, e = s.GetGlobalSettings(ctx)
	if e != nil || gs.FireAt != 0 || gs.FireMode != "auto" || gs.LeadMs != 42 {
		t.Fatal("catalog default not migrated")
	}
	job, e := s.GetJob(ctx, "a", "d")
	if e != nil || job.Status != "draft" || job.FireAt != 0 {
		t.Fatal("pending task armed")
	}
	gs.FireMode = "manual"
	gs.FireAt = time.Now().Add(time.Hour).UnixMilli()
	if e = s.SaveGlobalSettings(ctx, *gs); e != nil {
		t.Fatal(e)
	}
	if e = s.migrateSchedule(); e != nil {
		t.Fatal(e)
	}
	job, e = s.GetJob(ctx, "a", "d")
	if e != nil || job.Status != "draft" || job.FireAt != gs.FireAt {
		t.Fatal("manual schedule not preserved")
	}
}

func TestPersonalScheduleIsolation(t *testing.T) {
	ctx := t.Context()
	db := t.TempDir() + "/personal.db"
	s, err := Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	for _, id := range []string{"owner", "other"} {
		if err = s.CreateUser(ctx, User{ID: id, Username: id, Role: "user"}); err != nil {
			t.Fatal(err)
		}
		if err = s.UpsertJwxtAccount(ctx, JwxtAccount{UserID: id, StudentNo: id, Status: "active"}); err != nil {
			t.Fatal(err)
		}
		if err = s.CreateJob(ctx, Job{ID: id, UserID: id, Mode: "scheduled", Status: "draft"}, []JobTarget{{ID: id, ClassID: "class"}}); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Now().Add(time.Hour).UnixMilli()
	if s.ArmPersonalJob(ctx, "other", "owner", "class", "sample", 3, at) == nil || s.ArmPersonalJob(ctx, "owner", "owner", "different", "sample", 3, at) == nil {
		t.Fatal("accepted wrong owner or class")
	}
	if err = s.ArmPersonalJob(ctx, "owner", "owner", "class", "sample", 3, at); err != nil {
		t.Fatal(err)
	}
	if s.ArmPersonalJob(ctx, "owner", "owner", "class", "sample", 3, at+5000) == nil {
		t.Fatal("overwrote armed schedule")
	}
	s.Close()
	s, err = Open(db)
	if err != nil {
		t.Fatal(err)
	}
	for _, fire := range []int64{0, at + 60000, 0} {
		gs, err := s.GetGlobalSettings(ctx)
		if err != nil {
			t.Fatal(err)
		}
		gs.FireAt = fire
		if err := s.SaveGlobalSettings(ctx, *gs); err != nil {
			t.Fatal(err)
		}
		armed, err := s.ListArmedJobs(ctx)
		if err != nil || len(armed) != 1 || armed[0].UserID != "owner" || armed[0].FireAt != at || armed[0].PersonalRound != 3 {
			t.Fatal("personal schedule changed")
		}
		other, err := s.GetJob(ctx, "other", "other")
		if err != nil || other.Status != "draft" || other.FireAt != fire || other.PersonalRound != 0 {
			t.Fatal("other user affected")
		}
	}
}
