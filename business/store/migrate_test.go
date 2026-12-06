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
			name: "success",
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
			dbName: "test",
		},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			err := Migrate(sc.dbConn, sc.dbName, sc.basePath)
			if !errors.Is(err, sc.expectedErr) {
				t.Fatalf("unexpected error, wanted %v, got %v", sc.expectedErr, err)
			}
		})
	}
}
