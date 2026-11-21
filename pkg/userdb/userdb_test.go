package userdb

import (
	"context"
	"errors"
	"testing"
)

func TestUserDB_CRUD(t *testing.T) {
	ctx := context.Background()
	db, err := OpenWithOptions(Options{DBPath: ":memory:"})
	if err != nil {
		t.Fatalf("OpenWithOptions failed: %v", err)
	}
	defer db.Close()

	db.SetAdminUsers([]string{"root-admin"})

	_, err = db.GetUser(ctx, "missing")
	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}

	rec := &UserRecord{
		UserID: "alice",
		Status: StatusActive,
		Profile: ProfileJSON{
			UserProfile: UserProfile{
				UserID:   "alice",
				Channels: []string{"web"},
				Roles:    []string{"editor"},
			},
		},
	}
	if err := db.CreateUser(ctx, rec); err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}

	got, err := db.GetUser(ctx, "alice")
	if err != nil {
		t.Fatalf("GetUser failed: %v", err)
	}
	if got.Status != StatusActive || len(got.Profile.Roles) != 1 || got.Profile.Roles[0] != "editor" {
		t.Errorf("unexpected user record: %+v", got)
	}

	if err := db.SetRoles(ctx, "alice", []string{"viewer", "editor"}, "system"); err != nil {
		t.Fatalf("SetRoles failed: %v", err)
	}
	if err := db.SetChannels(ctx, "alice", []string{"web", "cli"}, "system"); err != nil {
		t.Fatalf("SetChannels failed: %v", err)
	}
	if err := db.SetStatus(ctx, "alice", StatusSuspended, "system"); err != nil {
		t.Fatalf("SetStatus failed: %v", err)
	}

	updated, err := db.GetUser(ctx, "alice")
	if err != nil {
		t.Fatalf("GetUser after update failed: %v", err)
	}
	if updated.Status != StatusSuspended || len(updated.Profile.Roles) != 2 || len(updated.Profile.Channels) != 2 {
		t.Errorf("unexpected updated record: %+v", updated)
	}

	if err := db.SetRoles(ctx, "alice", []string{"admin"}, "system"); err == nil {
		t.Fatal("expected setting admin role via DB to be rejected")
	}

	if err := db.DeleteUser(ctx, "alice"); err != nil {
		t.Fatalf("DeleteUser failed: %v", err)
	}
	if _, err := db.GetUser(ctx, "alice"); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound after deletion, got %v", err)
	}
}
