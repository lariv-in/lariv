package model_views

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/getters"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

type testField struct {
	name     string
	sqlType  pgdblib.SqlType
	required bool
	hasDef   bool
	defVal   any
}

func (f *testField) Name() string                      { return f.name }
func (f *testField) SqlType() (pgdblib.SqlType, error) { return f.sqlType, nil }
func (f *testField) IsRequired() bool                  { return f.required }
func (f *testField) Constraints() []pgdblib.Constraint { return nil }
func (f *testField) Default() any                      { return f.defVal }
func (f *testField) HasDefault() bool                  { return f.hasDef }

func newPostsModel() (pgdblib.Model, *testField, *testField) {
	id := &testField{name: "id", required: true, hasDef: true, defVal: 0, sqlType: "integer"}
	title := &testField{name: "title", required: true, sqlType: "text"}
	return pgdblib.Model{
		Table:  "posts",
		Fields: []pgdblib.ModelField{id, title},
	}, id, title
}

type fakeRows struct {
	data    [][]any
	idx     int
	closed  bool
	err     error
	started bool
}

func (r *fakeRows) Close()                                       { r.closed = true }
func (r *fakeRows) Err() error                                   { return r.err }
func (r *fakeRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *fakeRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *fakeRows) Conn() *pgx.Conn                              { return nil }
func (r *fakeRows) RawValues() [][]byte                          { return nil }

func (r *fakeRows) Next() bool {
	if r.closed || r.err != nil {
		return false
	}
	if !r.started {
		r.started = true
		r.idx = 0
	} else {
		r.idx++
	}
	if r.idx >= len(r.data) {
		r.closed = true
		return false
	}
	return true
}

func (r *fakeRows) Values() ([]any, error) {
	if r.closed || !r.started || r.idx >= len(r.data) {
		return nil, fmt.Errorf("Values called out of order")
	}
	return append([]any(nil), r.data[r.idx]...), nil
}

func (r *fakeRows) Scan(dest ...any) error {
	vals, err := r.Values()
	if err != nil {
		return err
	}
	if len(dest) != len(vals) {
		return fmt.Errorf("scan length mismatch")
	}
	for i := range dest {
		ptr, ok := dest[i].(*any)
		if !ok {
			return fmt.Errorf("dest[%d] is not *any", i)
		}
		*ptr = vals[i]
	}
	return nil
}

type fakeDB struct {
	lastSQL  string
	lastArgs []any
	rows     [][]any
	queryErr error
	calls    int
}

func (d *fakeDB) Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error) {
	d.lastSQL = sql
	d.lastArgs = append([]any(nil), arguments...)
	d.calls++
	return pgconn.CommandTag{}, d.queryErr
}

func (d *fakeDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	d.lastSQL = sql
	d.lastArgs = append([]any(nil), args...)
	d.calls++
	if d.queryErr != nil {
		return nil, d.queryErr
	}
	return &fakeRows{data: d.rows}, nil
}

func (d *fakeDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	rows, err := d.Query(ctx, sql, args...)
	if err != nil {
		return errRow{err: err}
	}
	return rowsRow{rows: rows}
}

type errRow struct{ err error }

func (r errRow) Scan(dest ...any) error { return r.err }

type rowsRow struct{ rows pgx.Rows }

func (r rowsRow) Scan(dest ...any) error {
	if !r.rows.Next() {
		if err := r.rows.Err(); err != nil {
			return err
		}
		return pgx.ErrNoRows
	}
	defer r.rows.Close()
	return r.rows.Scan(dest...)
}

func setupApp(model pgdblib.Model, db pgdblib.DBTX, next http.Handler) (*core.App, core.AppGetter[pgdblib.Model], core.AppGetter[http.Handler]) {
	app := &core.App{}
	app.SetItem(model, "models", "posts")
	app.SetItem(db, "db", "pg")
	app.SetItem(next, "handlers", "next")
	return app, app.Getter[pgdblib.Model]("models", "posts"), app.Getter[http.Handler]("handlers", "next")
}

func TestGettersDeferredUntilServeHTTP(t *testing.T) {
	model, _, _ := newPostsModel()
	db := &fakeDB{rows: [][]any{{int64(1), "hello"}}}

	var modelCalls, nextCalls atomic.Int32
	app := &core.App{}
	app.SetItem(model, "models", "posts")
	app.SetItem(pgdblib.DBTX(db), "db", "pg")
	app.SetItem(http.Handler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})), "handlers", "next")

	modelGetter := func(a *core.App) (pgdblib.Model, error) {
		modelCalls.Add(1)
		return a.Getter[pgdblib.Model]("models", "posts")(a)
	}
	nextGetter := func(a *core.App) (http.Handler, error) {
		nextCalls.Add(1)
		return a.Getter[http.Handler]("handlers", "next")(a)
	}

	h := Create(CreateOptions{App: app, Model: modelGetter, Next: nextGetter})
	if modelCalls.Load() != 0 || nextCalls.Load() != 0 {
		t.Fatalf("getters called during handler construction: model=%d next=%d", modelCalls.Load(), nextCalls.Load())
	}

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), getters.ContextKeyIn, map[string]any{"title": "hello"}))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if modelCalls.Load() != 1 || nextCalls.Load() != 1 {
		t.Fatalf("getters after ServeHTTP: model=%d next=%d, want 1 and 1", modelCalls.Load(), nextCalls.Load())
	}
}

func TestCreateInsertsAndSetsRecord(t *testing.T) {
	model, _, _ := newPostsModel()
	db := &fakeDB{rows: [][]any{{int64(7), "hello"}}}
	var gotRecord map[string]any
	var gotID any
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRecord, _ = r.Context().Value(defaultRecordKey).(map[string]any)
		gotID = r.Context().Value(defaultIDKey)
		w.WriteHeader(http.StatusOK)
	})
	app, modelG, nextG := setupApp(model, db, next)

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), getters.ContextKeyIn, map[string]any{
		"title":   "hello",
		"ignored": "x",
	}))
	rr := httptest.NewRecorder()
	Create(CreateOptions{App: app, Model: modelG, Next: nextG}).ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	if !strings.Contains(db.lastSQL, `INSERT INTO "posts"`) {
		t.Fatalf("sql = %s", db.lastSQL)
	}
	if !strings.Contains(db.lastSQL, `RETURNING`) {
		t.Fatalf("expected RETURNING in %s", db.lastSQL)
	}
	if len(db.lastArgs) != 1 || db.lastArgs[0] != "hello" {
		t.Fatalf("args = %#v", db.lastArgs)
	}
	if gotRecord["id"] != int64(7) || gotRecord["title"] != "hello" {
		t.Fatalf("record = %#v", gotRecord)
	}
	if gotID != int64(7) {
		t.Fatalf("id = %#v", gotID)
	}
}

func TestUpdateUsesIDAndSkipsIDInSet(t *testing.T) {
	model, _, _ := newPostsModel()
	db := &fakeDB{rows: [][]any{{int64(3), "updated"}}}
	var gotRecord map[string]any
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRecord, _ = r.Context().Value(defaultRecordKey).(map[string]any)
	})
	app, modelG, nextG := setupApp(model, db, next)

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	ctx := context.WithValue(req.Context(), defaultIDKey, int64(3))
	ctx = context.WithValue(ctx, getters.ContextKeyIn, map[string]any{"title": "updated", "id": int64(99)})
	req = req.WithContext(ctx)
	Update(UpdateOptions{App: app, Model: modelG, Next: nextG}).ServeHTTP(httptest.NewRecorder(), req)

	if !strings.Contains(db.lastSQL, `UPDATE "posts" SET`) {
		t.Fatalf("sql = %s", db.lastSQL)
	}
	if strings.Contains(db.lastSQL, `SET "id"`) {
		t.Fatalf("update should skip id column: %s", db.lastSQL)
	}
	if len(db.lastArgs) != 2 || db.lastArgs[0] != "updated" || db.lastArgs[1] != int64(3) {
		t.Fatalf("args = %#v", db.lastArgs)
	}
	if gotRecord["title"] != "updated" {
		t.Fatalf("record = %#v", gotRecord)
	}
}

func TestDeleteReturnsRecord(t *testing.T) {
	model, _, _ := newPostsModel()
	db := &fakeDB{rows: [][]any{{int64(2), "gone"}}}
	var gotRecord map[string]any
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRecord, _ = r.Context().Value(defaultRecordKey).(map[string]any)
	})
	app, modelG, nextG := setupApp(model, db, next)

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), defaultIDKey, int64(2)))
	Delete(DeleteOptions{App: app, Model: modelG, Next: nextG}).ServeHTTP(httptest.NewRecorder(), req)

	if !strings.Contains(db.lastSQL, `DELETE FROM "posts"`) {
		t.Fatalf("sql = %s", db.lastSQL)
	}
	if gotRecord["id"] != int64(2) {
		t.Fatalf("record = %#v", gotRecord)
	}
}

func TestListSetsRecords(t *testing.T) {
	model, _, _ := newPostsModel()
	db := &fakeDB{rows: [][]any{
		{int64(1), "a"},
		{int64(2), "b"},
	}}
	var gotRecords []map[string]any
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRecords, _ = r.Context().Value(defaultRecordsKey).([]map[string]any)
	})
	app, modelG, nextG := setupApp(model, db, next)

	List(ListOptions{App: app, Model: modelG, Next: nextG}).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	wantPrefix := `SELECT "posts"."id", "posts"."title" FROM "posts"`
	if db.lastSQL != wantPrefix {
		t.Fatalf("sql = %s, want %s", db.lastSQL, wantPrefix)
	}
	if len(gotRecords) != 2 || gotRecords[1]["title"] != "b" {
		t.Fatalf("records = %#v", gotRecords)
	}
}

func TestGetDetailSetsRecord(t *testing.T) {
	model, _, _ := newPostsModel()
	db := &fakeDB{rows: [][]any{{int64(9), "detail"}}}
	var gotRecord map[string]any
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRecord, _ = r.Context().Value(defaultRecordKey).(map[string]any)
	})
	app, modelG, nextG := setupApp(model, db, next)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), defaultIDKey, int64(9)))
	GetDetail(GetDetailOptions{App: app, Model: modelG, Next: nextG}).ServeHTTP(httptest.NewRecorder(), req)

	if !strings.Contains(db.lastSQL, `WHERE "posts"."id"`) {
		t.Fatalf("sql = %s", db.lastSQL)
	}
	if gotRecord["title"] != "detail" {
		t.Fatalf("record = %#v", gotRecord)
	}
}

func TestCustomContextKeys(t *testing.T) {
	model, _, _ := newPostsModel()
	db := &fakeDB{rows: [][]any{{int64(5), "custom"}}}
	const (
		inKey     = "form.values"
		idKey     = "post.id"
		recordKey = "post.record"
	)
	var gotRecord map[string]any
	var gotID any
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRecord, _ = r.Context().Value(recordKey).(map[string]any)
		gotID = r.Context().Value(idKey)
	})
	app, modelG, nextG := setupApp(model, db, next)

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), inKey, map[string]any{"title": "custom"}))
	Create(CreateOptions{
		App:    app,
		Model:  modelG,
		Next:   nextG,
		In:     inKey,
		Record: recordKey,
		ID:     idKey,
	}).ServeHTTP(httptest.NewRecorder(), req)

	if gotRecord["title"] != "custom" {
		t.Fatalf("record = %#v", gotRecord)
	}
	if gotID != int64(5) {
		t.Fatalf("id = %#v", gotID)
	}

	db.rows = [][]any{{int64(5), "detail"}}
	gotRecord = nil
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), idKey, int64(5)))
	GetDetail(GetDetailOptions{
		App:    app,
		Model:  modelG,
		Next:   nextG,
		ID:     idKey,
		Record: recordKey,
	}).ServeHTTP(httptest.NewRecorder(), req)

	if gotRecord["id"] != int64(5) {
		t.Fatalf("detail record = %#v", gotRecord)
	}
}

func TestMissingIDSetsErrorAndCallsNext(t *testing.T) {
	model, _, _ := newPostsModel()
	db := &fakeDB{}
	called := false
	var errs map[string]error
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		errs, _ = r.Context().Value(getters.ContextKeyError).(map[string]error)
	})
	app, modelG, nextG := setupApp(model, db, next)

	GetDetail(GetDetailOptions{App: app, Model: modelG, Next: nextG}).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if !called {
		t.Fatal("next was not called")
	}
	if errs["_global"] == nil || !strings.Contains(errs["_global"].Error(), "missing") {
		t.Fatalf("errors = %#v", errs)
	}
	if db.calls != 0 {
		t.Fatalf("db should not be queried, calls=%d", db.calls)
	}
}

func TestMissingNextReturns500(t *testing.T) {
	model, _, _ := newPostsModel()
	db := &fakeDB{}
	app := &core.App{}
	app.SetItem(model, "models", "posts")
	app.SetItem(pgdblib.DBTX(db), "db", "pg")

	nextGetter := func(*core.App) (http.Handler, error) {
		return nil, fmt.Errorf("no next")
	}
	rr := httptest.NewRecorder()
	Create(CreateOptions{
		App:   app,
		Model: app.Getter[pgdblib.Model]("models", "posts"),
		Next:  nextGetter,
	}).ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/", nil))

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rr.Code)
	}
	if db.calls != 0 {
		t.Fatalf("db should not be queried when next fails")
	}
}

func TestDBLookupFailureStillCallsNext(t *testing.T) {
	model, _, _ := newPostsModel()
	app := &core.App{}
	app.SetItem(model, "models", "posts")
	called := false
	var errs map[string]error
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		errs, _ = r.Context().Value(getters.ContextKeyError).(map[string]error)
	})
	app.SetItem(http.Handler(next), "handlers", "next")

	List(ListOptions{
		App:   app,
		Model: app.Getter[pgdblib.Model]("models", "posts"),
		Next:  app.Getter[http.Handler]("handlers", "next"),
	}).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if !called {
		t.Fatal("next was not called")
	}
	if errs["_global"] == nil || !strings.Contains(errs["_global"].Error(), "database not found") {
		t.Fatalf("errors = %#v", errs)
	}
}

func TestGetDetailNotFoundSetsError(t *testing.T) {
	model, _, _ := newPostsModel()
	db := &fakeDB{rows: nil}
	var errs map[string]error
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		errs, _ = r.Context().Value(getters.ContextKeyError).(map[string]error)
	})
	app, modelG, nextG := setupApp(model, db, next)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), defaultIDKey, int64(1)))
	GetDetail(GetDetailOptions{App: app, Model: modelG, Next: nextG}).ServeHTTP(httptest.NewRecorder(), req)

	if errs["_global"] == nil || !strings.Contains(errs["_global"].Error(), "record not found") {
		t.Fatalf("errors = %#v", errs)
	}
}

func TestDBStoredAsConcreteType(t *testing.T) {
	model, _, _ := newPostsModel()
	db := &fakeDB{rows: [][]any{{int64(1), "a"}, {int64(2), "b"}}}
	app := &core.App{}
	app.SetItem(model, "models", "posts")
	// Match pgdb plugin storage: concrete type in the app map, not an interface wrapper.
	app.SetItem(db, "db", "pg")
	var n int
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { n++ })
	app.SetItem(http.Handler(next), "handlers", "next")

	List(ListOptions{
		App:   app,
		Model: app.Getter[pgdblib.Model]("models", "posts"),
		Next:  app.Getter[http.Handler]("handlers", "next"),
	}).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if n != 1 {
		t.Fatalf("next calls = %d", n)
	}
	if db.calls != 1 {
		t.Fatalf("db calls = %d", db.calls)
	}
}
