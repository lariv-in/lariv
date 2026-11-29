package lib

import (
	"context"

	"github.com/lariv-in/lariv/core"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// The todo plugin reads and publishes these keys on core.App.
//
// Consumed:
//
//	db.pg                  *pgxpool.Pool, set by lariv.pgdb.
//	routes                 route map, set by lariv.http_server.
//	html_frags             fragment registry, set by lariv.http_server.
//	migrations             *migration.Registry, set by lariv.migration.
//	dashboard.apps         launchpad tile collection.
//	users.guards.auth      RequireAuth. Guests are redirected to login.
//	users.current_user     effective user ID, role, and superuser flag.
//	web_components         custom element registry.
//
// Published:
//
//	routes                         page list, modals, detail, and the websocket.
//	html_frags                     "lariv.todo.document", "lariv.todo.nav", "lariv.todo.body".
//	dashboard.apps["p_todo"]       the ToDo launchpad tile.
//	migrations["todo"]             schema migration for todo.todo_pages and todo.todos.
//	models.todo.page               *pgdb.Model for todo.todo_pages.
//	models.todo.item               *pgdb.Model for todo.todos.
//	todo.hub                       *Hub, per-page fanout for checklist sync.
//	web_components[lariv-todo-checklist]
const busNamespace = "todo"

// currentUserFunc is the unnamed type users publishes as users.current_user.
type currentUserFunc = func(context.Context) (int64, string, bool, bool)

func actorFromBus(app *core.App, ctx context.Context) (usersLib.Actor, bool) {
	fn, ok := app.GetItem[currentUserFunc]("users", "current_user")
	if !ok || fn == nil {
		return usersLib.Actor{}, false
	}
	id, role, superuser, ok := fn(ctx)
	if !ok {
		return usersLib.Actor{}, false
	}
	return usersLib.Actor{UserID: id, Role: role, Superuser: superuser}, true
}
