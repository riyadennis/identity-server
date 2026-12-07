package store

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
)

func TestMigrate(t *testing.T) {
	scenarios := []struct {
		name        string
		dbConn      *sql.DB
		dbName      string
		basePath    string
		expectedErr error
		// wantErr asserts a non-nil error when there is no specific sentinel to match.
		wantErr bool
	}{
		{
			name:        "empty database connection",
			dbConn:      nil,
			expectedErr: errEmptyDBConnection,
		},
		{
			name:        "empty database name",
			dbConn:      &sql.DB{},
			dbName:      "",
			expectedErr: errEmptyDatabaseName,
		},
		{
			// A failure while applying migrations must be surfaced, not swallowed.
			// WithInstance succeeds against the mock, then m.Up() reaches a query
			// that is intentionally left unmocked, so the driver errors out.
			name: "migration failure is propagated",
			dbConn: func() *sql.DB {
				conn, mock, err := sqlmock.New()
				assert.NoError(t, err)
				mock.ExpectPing()
				// postgres.WithInstance resolves the current database...
				mock.ExpectQuery(`SELECT CURRENT_DATABASE()`).
					WillReturnRows(sqlmock.NewRows([]string{"current_database"}).
						AddRow("test"))
				// ...then checks whether the schema_migrations table already exists.
				mock.ExpectQuery(`SELECT COUNT`).
					WillReturnRows(sqlmock.NewRows([]string{"count"}).
						AddRow(1))
				return conn
			}(),
			dbName:  "test",
			wantErr: true,
		},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			err := Migrate(sc.dbConn, sc.dbName, sc.basePath)
			if sc.wantErr {
				assert.Error(t, err)
				return
			}
			if !errors.Is(err, sc.expectedErr) {
				t.Fatalf("unexpected error, wanted %v, got %v", sc.expectedErr, err)
			}
		})
	}
}
