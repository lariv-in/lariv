package lib

import (
	"context"
	"log"
	"net/http"

	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

// wsUpgrader permits any Origin because route access is already gated by users.guards.auth and AllowAccess.
var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(*http.Request) bool { return true },
}

func handleWS(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromBus(app, r.Context())
	if !ok || actor.UserID <= 0 {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	pageID, err := pathID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	pool, err := poolFromBus(app)
	if err != nil {
		log.Printf("todo: ws pool: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	hub, err := hubFromBus(app)
	if err != nil {
		log.Printf("todo: ws hub: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	page, err := FindVisiblePage(r.Context(), pool, actor.UserID, pageID)
	if err != nil {
		log.Printf("todo: ws page lookup user_id=%d page_id=%d: %v", actor.UserID, pageID, err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if page == nil {
		http.NotFound(w, r)
		return
	}
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("todo: ws upgrade: %v", err)
		return
	}
	defer conn.Close()
	serveSocket(conn, pool, hub, actor.UserID, pageID)
}

type wsMsg struct {
	data []byte
	err  error
}

// serveSocket subscribes before the sync handshake so live events arriving during
// the initial batch/snapshot cannot be missed, and resnapshots whenever sub lags.
func serveSocket(conn *websocket.Conn, pool *pgxpool.Pool, hub *Hub, userID, pageID int64) {
	sub := hub.Subscribe(pageID)
	defer sub.Close()
	incoming := make(chan wsMsg, 8)
	go func() {
		for {
			_, data, err := conn.ReadMessage()
			incoming <- wsMsg{data: data, err: err}
			if err != nil {
				return
			}
		}
	}()

	synced := false
	for {
		if !synced {
			msg, ok := <-incoming
			if !ok || msg.err != nil {
				return
			}
			done, err := handleText(conn, pool, hub, sub, userID, pageID, msg.data)
			if err != nil {
				return
			}
			synced = done
			continue
		}
		select {
		case msg, ok := <-incoming:
			if !ok || msg.err != nil {
				return
			}
			if _, err := handleText(conn, pool, hub, sub, userID, pageID, msg.data); err != nil {
				return
			}
		case event, ok := <-sub.C:
			if !ok {
				return
			}
			if sub.Lagged() {
				if err := resnapshot(conn, pool, hub, sub, userID, pageID); err != nil {
					return
				}
				continue
			}
			if err := writeJSON(conn, event); err != nil {
				return
			}
		}
	}
}

// handleText applies one frame. The bool is true after a sync handshake.
func handleText(conn *websocket.Conn, pool *pgxpool.Pool, hub *Hub, sub *Subscription, userID, pageID int64, data []byte) (bool, error) {
	incoming, err := ParseIncoming(string(data))
	if err != nil {
		log.Printf("todo: ignored ws frame: %v", err)
		return false, writeError(conn, "Could not read that change.")
	}
	if incoming.Sync {
		return true, handshake(conn, pool, hub, sub, userID, pageID, incoming.Ops)
	}
	return false, handleOps(conn, pool, hub, userID, pageID, incoming.Ops)
}

// handshake applies any queued sync ops and loads the snapshot atomically under the
// page write lock, broadcasts committed events, and drains sub before replying with snapshot.
func handshake(conn *websocket.Conn, pool *pgxpool.Pool, hub *Hub, sub *Subscription, userID, pageID int64, ops []ClientOp) error {
	todos, err := func() ([]TodoJSON, error) {
		unlock := hub.LockPage(pageID)
		defer unlock()
		ctx := context.Background()
		tx, err := beginTx(ctx, pool)
		if err != nil {
			log.Printf("todo: begin sync user_id=%d page_id=%d: %v", userID, pageID, err)
			return nil, err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		applied, err := ApplyOps(ctx, tx, userID, pageID, ops)
		if err != nil {
			log.Printf("todo: apply sync user_id=%d page_id=%d: %v", userID, pageID, err)
			return nil, err
		}
		todos, err := LoadSnapshot(ctx, tx, userID, pageID)
		if err != nil {
			log.Printf("todo: snapshot user_id=%d page_id=%d: %v", userID, pageID, err)
			return nil, err
		}
		if err := tx.Commit(ctx); err != nil {
			log.Printf("todo: commit sync user_id=%d page_id=%d: %v", userID, pageID, err)
			return nil, err
		}
		for _, event := range applied.Events {
			hub.Publish(pageID, event)
		}
		sub.Drain()
		return todos, nil
	}()
	if err != nil {
		return writeError(conn, "Could not save changes.")
	}
	return writeSnapshot(conn, todos)
}

func handleOps(conn *websocket.Conn, pool *pgxpool.Pool, hub *Hub, userID, pageID int64, ops []ClientOp) error {
	rejects, err := applyAndPublish(pool, hub, userID, pageID, ops)
	if err != nil {
		return writeError(conn, "Could not save changes.")
	}
	for _, reject := range rejects {
		if err := writeReject(conn, reject); err != nil {
			return err
		}
	}
	return nil
}

func applyAndPublish(pool *pgxpool.Pool, hub *Hub, userID, pageID int64, ops []ClientOp) ([]SpliceReject, error) {
	unlock := hub.LockPage(pageID)
	defer unlock()
	ctx := context.Background()
	tx, err := beginTx(ctx, pool)
	if err != nil {
		log.Printf("todo: begin op user_id=%d page_id=%d: %v", userID, pageID, err)
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	applied, err := ApplyOps(ctx, tx, userID, pageID, ops)
	if err != nil {
		log.Printf("todo: apply op user_id=%d page_id=%d: %v", userID, pageID, err)
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		log.Printf("todo: commit op user_id=%d page_id=%d: %v", userID, pageID, err)
		return nil, err
	}
	for _, event := range applied.Events {
		hub.Publish(pageID, event)
	}
	return applied.Rejects, nil
}

func resnapshot(conn *websocket.Conn, pool *pgxpool.Pool, hub *Hub, sub *Subscription, userID, pageID int64) error {
	todos, err := func() ([]TodoJSON, error) {
		unlock := hub.LockPage(pageID)
		defer unlock()
		todos, err := LoadSnapshot(context.Background(), pool, userID, pageID)
		if err != nil {
			log.Printf("todo: resnapshot user_id=%d page_id=%d: %v", userID, pageID, err)
			return nil, err
		}
		sub.Drain()
		return todos, nil
	}()
	if err != nil {
		return writeError(conn, "Could not save changes.")
	}
	return writeSnapshot(conn, todos)
}

func writeSnapshot(conn *websocket.Conn, todos []TodoJSON) error {
	if todos == nil {
		todos = []TodoJSON{}
	}
	return writeJSON(conn, struct {
		Type  string     `json:"type"`
		Todos []TodoJSON `json:"todos"`
	}{Type: "snapshot", Todos: todos})
}

func writeReject(conn *websocket.Conn, reject SpliceReject) error {
	return writeJSON(conn, struct {
		Type string   `json:"type"`
		OpID string   `json:"op_id"`
		Todo TodoJSON `json:"todo"`
	}{Type: "reject", OpID: reject.OpID, Todo: reject.Todo})
}

func writeError(conn *websocket.Conn, message string) error {
	return writeJSON(conn, struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	}{Type: "error", Message: message})
}

func writeJSON(conn *websocket.Conn, value any) error {
	if err := conn.WriteJSON(value); err != nil {
		log.Printf("todo: ws send closed: %v", err)
		return err
	}
	return nil
}
