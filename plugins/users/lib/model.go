package lib

import (
	"errors"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// defaultTimezone is the fallback IANA timezone used when neither the user row
// nor [users].defaultTimezone provides a valid zone.
const defaultTimezone = "Asia/Kolkata"

// User is one row of "users"."users". Password and PasswordSalt are omitted
// from public list and detail scans and populated only by auth queries.
type User struct {
	ID            int64
	CreatedAt     *time.Time
	UpdatedAt     *time.Time
	Name          string
	Email         *string
	Phone         pgdb.PhoneNumber // Normalized E.164 phone number; empty string when unset.
	Role          string
	Password      []byte
	PasswordSalt  []byte
	Timezone      string
	LastLoginTime *time.Time
}

// Model returns the *pgdb.Model catalog stored at ("models", "lariv", "user").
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
