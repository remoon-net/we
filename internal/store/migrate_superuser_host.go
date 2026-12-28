package store

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	// InitialSuperuserEmail and InitialSuperuserPassword are the seeded admin
	// account of a fresh install (admin panel lives on we.localhost).
	InitialSuperuserEmail    = "admin@we.localhost"
	InitialSuperuserPassword = "admin@we.localhost"

	legacySuperuserEmail    = "admin@we-net.localhost"
	legacySuperuserPassword = "admin@we-net.localhost"
)

func init() {
	core.AppMigrations.Register(migrateSuperuserHostUp, migrateSuperuserHostDown, "1797760000_superuser_we_localhost.go")
}

// migrateSuperuserHostUp renames the untouched legacy admin account
// admin@we-net.localhost to admin@we.localhost; the password follows only when
// it is still the old default.
func migrateSuperuserHostUp(app core.App) error {
	return renameSuperuser(app, legacySuperuserEmail, InitialSuperuserEmail, legacySuperuserPassword, InitialSuperuserPassword)
}

func migrateSuperuserHostDown(app core.App) error {
	return renameSuperuser(app, InitialSuperuserEmail, legacySuperuserEmail, InitialSuperuserPassword, legacySuperuserPassword)
}

func renameSuperuser(app core.App, fromEmail, toEmail, fromPassword, toPassword string) error {
	col, err := app.FindCachedCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		return err
	}
	rec, err := app.FindAuthRecordByEmail(col, fromEmail)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	if _, err := app.FindAuthRecordByEmail(col, toEmail); err == nil {
		return nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	rec.SetEmail(toEmail)
	if rec.ValidatePassword(fromPassword) {
		rec.SetPassword(toPassword)
	}
	return app.Save(rec)
}
