package model_views

import (
	"context"
	"fmt"
	"maps"
	"net/http"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/getters"
	pgdblib "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

const (
	defaultIDKey      = "$id"
	defaultRecordKey  = "$record"
	defaultRecordsKey = "$records"
)

type resolved struct {
	model pgdblib.Model
	db    pgdblib.DBTX
	next  http.Handler
}

func resolveNext(app *core.App, next core.AppGetter[http.Handler]) (http.Handler, error) {
	if app == nil {
		return nil, fmt.Errorf("model_views: nil app")
	}
	if next == nil {
		return nil, fmt.Errorf("model_views: nil next getter")
	}
	h, err := next(app)
	if err != nil {
		return nil, err
	}
	if h == nil {
		return nil, fmt.Errorf("model_views: next handler is nil")
	}
	return h, nil
}

func resolveModelAndDB(app *core.App, model core.AppGetter[pgdblib.Model]) (pgdblib.Model, pgdblib.DBTX, error) {
	var zero pgdblib.Model
	if app == nil {
		return zero, nil, fmt.Errorf("model_views: nil app")
	}
	if model == nil {
		return zero, nil, fmt.Errorf("model_views: nil model getter")
	}
	m, err := model(app)
	if err != nil {
		return zero, nil, err
	}
	db, ok := app.GetItem[pgdblib.DBTX]("db", "pg")
	if !ok || db == nil {
		return zero, nil, fmt.Errorf("model_views: database not found at db.pg")
	}
	return m, db, nil
}

func serveNext(w http.ResponseWriter, r *http.Request, next http.Handler, ctx context.Context) {
	next.ServeHTTP(w, r.WithContext(ctx))
}

func withGlobalError(ctx context.Context, err error) context.Context {
	errs, _ := ctx.Value(getters.ContextKeyError).(map[string]error)
	out := map[string]error{}
	maps.Copy(out, errs)
	out["_global"] = err
	return context.WithValue(ctx, getters.ContextKeyError, out)
}

func failNext(w http.ResponseWriter, r *http.Request, next http.Handler, err error) {
	ctx := withGlobalError(r.Context(), err)
	serveNext(w, r, next, ctx)
}

func contextKeyOr(key, fallback any) any {
	if key == nil {
		return fallback
	}
	if s, ok := key.(string); ok && s == "" {
		return fallback
	}
	return key
}

func inputMap(ctx context.Context, key any) map[string]any {
	values, _ := ctx.Value(contextKeyOr(key, getters.ContextKeyIn)).(map[string]any)
	return values
}

func idFromContext(ctx context.Context, key any) (any, error) {
	k := contextKeyOr(key, defaultIDKey)
	id := ctx.Value(k)
	if id == nil {
		return nil, fmt.Errorf("model_views: missing %#v", k)
	}
	return id, nil
}

func idField(model *pgdblib.Model) (pgdblib.ModelField, error) {
	f, ok := model.Field("id")
	if !ok || f == nil {
		return nil, fmt.Errorf("model_views: model has no id field")
	}
	return f, nil
}

func returningFields(model *pgdblib.Model) []pgdblib.ModelField {
	out := make([]pgdblib.ModelField, 0, len(model.Fields))
	for _, f := range model.Fields {
		if f != nil {
			out = append(out, f)
		}
	}
	return out
}

func fieldValuesFromInput(model *pgdblib.Model, values map[string]any, skipID bool) []pgdblib.FieldValues {
	if len(values) == 0 {
		return nil
	}
	out := make([]pgdblib.FieldValues, 0, len(values))
	for _, f := range model.Fields {
		if f == nil {
			continue
		}
		name := f.Name()
		if skipID && name == "id" {
			continue
		}
		v, ok := values[name]
		if !ok {
			continue
		}
		out = append(out, pgdblib.FieldValues{Field: f, Value: v})
	}
	return out
}

// run resolves the next handler first (hard 500 on failure), then model and DB.
// Operation failures are stored on $error and the next handler still runs.
func run(app *core.App, model core.AppGetter[pgdblib.Model], next core.AppGetter[http.Handler], op func(context.Context, resolved) (context.Context, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, err := resolveNext(app, next)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		m, db, err := resolveModelAndDB(app, model)
		if err != nil {
			failNext(w, r, h, err)
			return
		}

		res := resolved{model: m, db: db, next: h}
		ctx, err := op(r.Context(), res)
		if err != nil {
			failNext(w, r, h, err)
			return
		}
		serveNext(w, r, h, ctx)
	})
}
