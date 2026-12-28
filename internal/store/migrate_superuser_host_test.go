package store

import (
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestMigrateSuperuserHostRenamesLegacyAdmin(t *testing.T) {
	app := bootstrapTestApp(t)
	col, err := app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		t.Fatalf("find superusers collection: %v", err)
	}
	rec := core.NewRecord(col)
	rec.SetEmail(legacySuperuserEmail)
	rec.SetPassword(legacySuperuserPassword)
	if err := app.Save(rec); err != nil {
		t.Fatalf("create legacy superuser: %v", err)
	}

	if err := migrateSuperuserHostUp(app); err != nil {
		t.Fatalf("migrateSuperuserHostUp: %v", err)
	}
	renamed, err := app.FindAuthRecordByEmail(core.CollectionNameSuperusers, InitialSuperuserEmail)
	if err != nil {
		t.Fatalf("renamed superuser not found: %v", err)
	}
	if renamed.Id != rec.Id {
		t.Fatalf("renamed id = %s, want %s", renamed.Id, rec.Id)
	}
	if !renamed.ValidatePassword(InitialSuperuserPassword) {
		t.Fatal("default password should follow the email rename")
	}
	if _, err := app.FindAuthRecordByEmail(core.CollectionNameSuperusers, legacySuperuserEmail); err == nil {
		t.Fatal("legacy email still exists after migration")
	}
}

func TestMigrateSuperuserHostKeepsChangedPassword(t *testing.T) {
	app := bootstrapTestApp(t)
	col, err := app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		t.Fatalf("find superusers collection: %v", err)
	}
	rec := core.NewRecord(col)
	rec.SetEmail(legacySuperuserEmail)
	rec.SetPassword("custom-secret-password")
	if err := app.Save(rec); err != nil {
		t.Fatalf("create legacy superuser: %v", err)
	}

	if err := migrateSuperuserHostUp(app); err != nil {
		t.Fatalf("migrateSuperuserHostUp: %v", err)
	}
	renamed, err := app.FindAuthRecordByEmail(core.CollectionNameSuperusers, InitialSuperuserEmail)
	if err != nil {
		t.Fatalf("renamed superuser not found: %v", err)
	}
	if !renamed.ValidatePassword("custom-secret-password") {
		t.Fatal("custom password must be preserved")
	}
}
