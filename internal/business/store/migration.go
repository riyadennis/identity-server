package store

import (
	"database/sql"
	"errors"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/sirupsen/logrus"
)

var (
	errEmptyDBConnection       = errors.New("empty database connection")
	errEmptyDatabaseName       = errors.New("no database set in  config")
	errMigrationInitialisation = errors.New("failed to initialise migration")
	errInvalidDataInDB         = errors.New("invalid data in auth")
)

// will create all the tables in the migrations folder.
func Migrate(db *sql.DB, dbName, migrationPath string) error {
	if db == nil {
		return errEmptyDBConnection
	}
	if dbName == "" {
		return errEmptyDatabaseName
	}

	driver, err := postgres.WithInstance(db, &postgres.Config{
		DatabaseName: dbName,
	})
	if err != nil {
		return err
	}

	m, err := migrate.NewWithDatabaseInstance(
		"file://"+migrationPath,
		dbName,
		driver)
	if err != nil {
		logrus.Errorf("failed to initialise migration: %v", err)
		return errMigrationInitialisation
	}

	// ErrNoChange means the schema is already up to date, which is not a failure.
	// Any other error is a real migration failure and must be propagated.
	err = m.Up()
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		logrus.Errorf("failed to run migrations: %v", err)
		return err
	}

	return nil
}
