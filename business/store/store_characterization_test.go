package store

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests in this file are characterization tests: they lock in the CURRENT
// behaviour of UpdateUser, ToggleActive and Read exactly as the code behaves
// today, including edge cases that look like bugs. They are deliberately not
// assertions about what the code *should* do. See the "SUSPICIOUS BEHAVIOUR"
// comments for behaviours worth reviewing.

func TestDB_UpdateUser_Characterization(t *testing.T) {
	const updateStmt = `UPDATE identity_users SET first_name`

	scenarios := []struct {
		name         string
		db           *Postgres
		userID       string
		input        *User
		expectedUser *User
		expectedErr  error
	}{
		{
			name:        "nil connection returns errEmptyDBConnection",
			db:          &Postgres{},
			userID:      "user-123",
			input:       &User{},
			expectedErr: errEmptyDBConnection,
		},
		{
			name: "prepare failure is returned verbatim",
			db: func() *Postgres {
				conn, mock, err := sqlmock.New()
				require.NoError(t, err)
				mock.ExpectPrepare(updateStmt).WillReturnError(errors.New("prepare error"))
				return NewDB(conn)
			}(),
			userID:      "user-123",
			input:       &User{FirstName: "Jane"},
			expectedErr: errors.New("prepare error"),
		},
		{
			name: "exec failure is returned verbatim",
			db: func() *Postgres {
				conn, mock, err := sqlmock.New()
				require.NoError(t, err)
				mock.ExpectPrepare(updateStmt).
					ExpectExec().WillReturnError(errors.New("exec error"))
				return NewDB(conn)
			}(),
			userID:      "user-123",
			input:       &User{FirstName: "Jane"},
			expectedErr: errors.New("exec error"),
		},
		{
			name: "zero rows affected reports a fresh 'user not found' error",
			db: func() *Postgres {
				conn, mock, err := sqlmock.New()
				require.NoError(t, err)
				mock.ExpectPrepare(updateStmt).
					ExpectExec().WillReturnResult(sqlmock.NewResult(0, 0))
				return NewDB(conn)
			}(),
			userID:      "nonexistent",
			input:       &User{FirstName: "Jane"},
			expectedErr: errors.New("user not found"),
		},
		{
			name: "success re-reads the row via Retrieve and returns it",
			db: func() *Postgres {
				conn, mock, err := sqlmock.New()
				require.NoError(t, err)
				mock.ExpectPrepare(updateStmt).
					ExpectExec().
					WithArgs("Jane", "Smith", "Acme", "54321", "user-123").
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectPrepare(regexp.QuoteMeta(RetrieveQuery)).
					ExpectQuery().
					WithArgs("user-123").
					WillReturnRows(sqlmock.NewRows(
						[]string{"first_name", "last_name", "email", "company", "post_code", "created_by", "active", "created_at", "updated_at", "role"}).
						AddRow("Jane", "Smith", "jane@test.com", "Acme", "54321", "", true, "2024-01-01", "2024-01-02", "user"))
				return NewDB(conn)
			}(),
			userID: "user-123",
			input:  &User{FirstName: "Jane", LastName: "Smith", Company: "Acme", PostCode: "54321"},
			expectedUser: &User{
				ID:        "user-123",
				FirstName: "Jane",
				LastName:  "Smith",
				Email:     "jane@test.com",
				Company:   "Acme",
				PostCode:  "54321",
				Active:    true,
				CreatedAt: "2024-01-01",
				UpdatedAt: "2024-01-02",
				Role:      "user",
			},
		},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			user, err := sc.db.UpdateUser(context.Background(), sc.userID, sc.input)
			assert.Equal(t, sc.expectedErr, err)
			assert.Equal(t, sc.expectedUser, user)
		})
	}
}

func TestDB_ToggleActive_Characterization(t *testing.T) {
	const toggleStmt = `UPDATE identity_users SET active = NOT active`

	scenarios := []struct {
		name           string
		db             *Postgres
		userID         string
		expectedActive bool
		expectedErr    error
	}{
		{
			name: "exec failure is returned verbatim",
			db: func() *Postgres {
				conn, mock, err := sqlmock.New()
				require.NoError(t, err)
				mock.ExpectExec(toggleStmt).WillReturnError(errors.New("exec error"))
				return NewDB(conn)
			}(),
			userID:      "user-123",
			expectedErr: errors.New("exec error"),
		},
		{
			name: "zero rows affected reports a fresh 'user not found' error",
			db: func() *Postgres {
				conn, mock, err := sqlmock.New()
				require.NoError(t, err)
				mock.ExpectExec(toggleStmt).WillReturnResult(sqlmock.NewResult(0, 0))
				return NewDB(conn)
			}(),
			userID:      "nonexistent",
			expectedErr: errors.New("user not found"),
		},
		{
			name: "success returns the active value read back by Retrieve",
			db: func() *Postgres {
				conn, mock, err := sqlmock.New()
				require.NoError(t, err)
				mock.ExpectExec(toggleStmt).
					WithArgs("user-123").
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectPrepare(regexp.QuoteMeta(RetrieveQuery)).
					ExpectQuery().
					WithArgs("user-123").
					WillReturnRows(sqlmock.NewRows(
						[]string{"first_name", "last_name", "email", "company", "post_code", "created_by", "active", "created_at", "updated_at", "role"}).
						AddRow("John", "Doe", "john@test.com", "", "", "", false, "2024-01-01", "2024-01-01", "user"))
				return NewDB(conn)
			}(),
			userID:         "user-123",
			expectedActive: false,
		},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			active, err := sc.db.ToggleActive(context.Background(), sc.userID)
			assert.Equal(t, sc.expectedErr, err)
			assert.Equal(t, sc.expectedActive, active)
		})
	}
}

// SUSPICIOUS BEHAVIOUR: ToggleActive reports 1 row affected (so it does NOT
// return "user not found"), then immediately calls Retrieve. If Retrieve finds
// no row it returns (nil, nil) — and ToggleActive dereferences user.Active,
// panicking on a nil pointer. This test captures that the current code panics
// rather than returning an error in this (racy) window.
func TestDB_ToggleActive_PanicsWhenRetrieveReturnsNoRow(t *testing.T) {
	conn, mock, err := sqlmock.New()
	require.NoError(t, err)
	mock.ExpectExec(`UPDATE identity_users SET active = NOT active`).
		WithArgs("user-123").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectPrepare(regexp.QuoteMeta(RetrieveQuery)).
		ExpectQuery().
		WithArgs("user-123").
		WillReturnError(sql.ErrNoRows)

	db := NewDB(conn)
	assert.Panics(t, func() {
		_, _ = db.ToggleActive(context.Background(), "user-123")
	})
}

// SUSPICIOUS BEHAVIOUR: Read's doc comment says it "will return nil if the user
// is not found", but when the query yields no rows the for-rows loop never runs
// and Read returns a NON-nil, fully zero-valued *User with a nil error. Callers
// that expect nil (e.g. business.UserCredentialsInDB treats nil as "not found")
// will instead see a blank user. This test captures that current behaviour.
func TestDB_Read_NoRowsReturnsEmptyUser(t *testing.T) {
	conn, mock, err := sqlmock.New()
	require.NoError(t, err)
	mock.ExpectQuery(regexp.QuoteMeta(ReadQuery)).
		WithArgs("missing@test.com").
		WillReturnRows(sqlmock.NewRows(
			[]string{"id", "first_name", "last_name", "email", "company", "post_code", "created_by", "active", "created_at", "updated_at"}))

	user, err := NewDB(conn).Read(context.Background(), "missing@test.com")
	assert.NoError(t, err)
	assert.NotNil(t, user)
	assert.Equal(t, &User{}, user)
}
