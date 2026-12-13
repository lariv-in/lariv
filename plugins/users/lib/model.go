package lib

import (
	"errors"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

const defaultTimezone = "Asia/Kolkata"

// User is one row of "users"."users". Password fields are omitted from list and detail scans.
type User struct {
	ID            int64
	CreatedAt     *time.Time
	UpdatedAt     *time.Time
	Name          string
	Email         *string
	Phone         pgdb.PhoneNumber
	Role          string
	Password      []byte
	PasswordSalt  []byte
	Timezone      string
	LastLoginTime *time.Time
}

// Model returns the column catalog stored at models / lariv / user.
func Model(app *core.App) (*pgdb.Model, error) {
	model, ok := app.GetItem[*pgdb.Model]("models", "lariv", "user")
	if !ok || model == nil {
		return nil, errors.New("user model not found")
	}
	return model, nil
}

func installModel(app *core.App) {
	id := &pgdb.Field[int64]{Column: "id", Required: true, HasDef: true}
	createdAt := &pgdb.Field[*time.Time]{Column: "created_at"}
	updatedAt := &pgdb.Field[*time.Time]{Column: "updated_at"}
	name := &pgdb.Field[string]{Column: "name", Required: true}
	email := &pgdb.Field[*string]{Column: "email"}
	phone := &pgdb.Field[pgdb.PhoneNumber]{Column: "phone", Required: true, HasDef: true, DefaultVal: pgdb.PhoneNumber("")}
	role := &pgdb.Field[string]{Column: "role", Required: true}
	password := &pgdb.Field[[]byte]{Column: "password"}
	passwordSalt := &pgdb.Field[[]byte]{Column: "password_salt"}
	timezone := &pgdb.Field[string]{Column: "timezone", Required: true, HasDef: true, DefaultVal: defaultTimezone}
	lastLogin := &pgdb.Field[*time.Time]{Column: "last_login_time"}

	app.SetItem(&pgdb.Model{
		Schema:             "users",
		Table:              "users",
		DefaultSearchField: "name",
		// Secrets never reach the Lucene parser or its editor schema.
		LuceneExclude: []string{"password", "password_salt"},
		Fields: []pgdb.ModelField{
			id,
			createdAt,
			updatedAt,
			name,
			email,
			phone,
			role,
			password,
			passwordSalt,
			timezone,
			lastLogin,
		},
	}, "models", "lariv", "user")
}
