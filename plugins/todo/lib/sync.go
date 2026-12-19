package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DB is the subset of a pool or transaction the sync code uses.
type DB interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, arguments ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, arguments ...any) pgx.Row
}

// ClientOp is one mutation from the browser. OpID is echoed on the resulting event.
type ClientOp struct {
	Type     string `json:"type"`
	OpID     string `json:"op_id"`
	ClientID string `json:"client_id"`
	Title    string `json:"title"`
	Checked  bool   `json:"checked"`
	ID       *int64 `json:"id"`
	Rev      int64  `json:"rev"`
	Index    uint32 `json:"index"`
	Delete   uint32 `json:"delete"`
	Insert   string `json:"insert"`
}

// TodoJSON is a row the server sends to every connected client for this page.
type TodoJSON struct {
	ID        int64      `json:"id"`
	ClientID  string     `json:"client_id"`
	Title     string     `json:"title"`
	Checked   bool       `json:"checked"`
	Rev       int64      `json:"rev"`
	Order     int64      `json:"order"`
	UpdatedAt *time.Time `json:"updated_at"`
}

// SpliceReject is a splice the server refused because rev was stale.
// It is sent only to the socket that submitted it.
type SpliceReject struct {
	OpID string
	Todo TodoJSON
}

// ApplyResult is broadcast events plus splice revisions the caller reports on the submitting socket.
type ApplyResult struct {
	Events  []ServerEvent
	Rejects []SpliceReject
}

// ServerEvent is a live event broadcast after a committed write.
type ServerEvent struct {
	kind     string
	opID     string
	todo     *TodoJSON
	id       *int64
	clientID string
	rev      int64
	index    uint32
	deleteN  uint32
	insert   string
	hasIndex bool
}

// Incoming is a sync batch or one op.
type Incoming struct {
	Sync bool
	Ops  []ClientOp
}

// ParseIncoming parses a WebSocket text frame. sync carries a batch; anything else is one op.
func ParseIncoming(text string) (Incoming, error) {
	var value map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		return Incoming{}, fmt.Errorf("invalid json: %w", err)
	}
	kind := ""
	if raw, ok := value["type"]; ok {
		if err := json.Unmarshal(raw, &kind); err != nil {
			return Incoming{}, fmt.Errorf("invalid json: %w", err)
		}
	}
	if kind == "sync" {
		raw, ok := value["ops"]
		if !ok {
			return Incoming{Sync: true}, nil
		}
		var ops []ClientOp
		if err := json.Unmarshal(raw, &ops); err != nil {
			return Incoming{}, fmt.Errorf("invalid sync ops: %w", err)
		}
		for _, op := range ops {
			if err := knownOp(op.Type); err != nil {
				return Incoming{}, fmt.Errorf("invalid sync ops: %w", err)
			}
		}
		return Incoming{Sync: true, Ops: ops}, nil
	}
	var op ClientOp
	if err := json.Unmarshal([]byte(text), &op); err != nil {
		return Incoming{}, fmt.Errorf("invalid op: %w", err)
	}
	if err := knownOp(op.Type); err != nil {
		return Incoming{}, err
	}
	return Incoming{Ops: []ClientOp{op}}, nil
}

func knownOp(kind string) error {
	switch kind {
	case "create", "splice_title", "set_checked", "delete", "move":
		return nil
	default:
		return fmt.Errorf("invalid op: %s", kind)
	}
}

// ApplyOps applies ops in order for one page the user created.
// Creates with the same client_id return the existing row.
func ApplyOps(ctx context.Context, db DB, userID, pageID int64, ops []ClientOp) (ApplyResult, error) {
	events := make([]ServerEvent, 0, len(ops))
	var rejects []SpliceReject
	for i := range ops {
		event, reject, ok, err := applyOne(ctx, db, userID, pageID, &ops[i])
		if err != nil {
			return ApplyResult{}, err
		}
		if ok {
			events = append(events, event)
		} else {
			rejects = append(rejects, reject)
		}
	}
	return ApplyResult{Events: events, Rejects: rejects}, nil
}

// LoadSnapshot returns this page's todos in order. Missing client_id values are filled in.
// A page the user did not create yields an empty list.
func LoadSnapshot(ctx context.Context, db DB, userID, pageID int64) ([]TodoJSON, error) {
	rows, err := ownedTodos(ctx, db, userID, pageID)
	if err != nil {
		return nil, err
	}
	out := make([]TodoJSON, 0, len(rows))
	for _, row := range rows {
		row, err = ensureClientID(ctx, db, row)
		if err != nil {
			return nil, err
		}
		out = append(out, todoJSONFrom(row))
	}
	return out, nil
}

func applyOne(ctx context.Context, db DB, userID, pageID int64, op *ClientOp) (ServerEvent, SpliceReject, bool, error) {
	switch op.Type {
	case "create":
		return applyCreate(ctx, db, userID, pageID, op)
	case "splice_title":
		return applySpliceOp(ctx, db, userID, pageID, op)
	case "set_checked":
		return applyChecked(ctx, db, userID, pageID, op)
	case "delete":
		return applyDelete(ctx, db, userID, pageID, op)
	case "move":
		return applyMove(ctx, db, userID, pageID, op)
	default:
		return ServerEvent{}, SpliceReject{}, false, fmt.Errorf("invalid op: %s", op.Type)
	}
}

// applyCreate inserts a new todo item idempotently by client_id. Empty client_id
// or a page not owned by userID yields a delete event so the client reconciles.
func applyCreate(ctx context.Context, db DB, userID, pageID int64, op *ClientOp) (ServerEvent, SpliceReject, bool, error) {
	if op.ClientID == "" {
		return deleteEvent(op.OpID, nil, ""), SpliceReject{}, true, nil
	}
	page, err := FindVisiblePage(ctx, db, userID, pageID)
	if err != nil {
		return ServerEvent{}, SpliceReject{}, false, err
	}
	if page == nil {
		return deleteEvent(op.OpID, nil, op.ClientID), SpliceReject{}, true, nil
	}
	if existing, err := findByClientID(ctx, db, userID, pageID, op.ClientID); err != nil {
		return ServerEvent{}, SpliceReject{}, false, err
	} else if existing != nil {
		return upsertEvent(op.OpID, *existing), SpliceReject{}, true, nil
	}
	order, err := nextOrder(ctx, db, userID, pageID)
	if err != nil {
		return ServerEvent{}, SpliceReject{}, false, err
	}
	now := time.Now().UTC()
	row, err := insertTodo(ctx, db, Item{
		CreatedAt:  &now,
		UpdatedAt:  &now,
		UserID:     userID,
		Checked:    op.Checked,
		Title:      op.Title,
		TitleRev:   0,
		ClientID:   &op.ClientID,
		TodoPageID: pageID,
		Order:      order,
	})
	if err != nil {
		if isUniqueViolation(err) {
			existing, ferr := findByClientID(ctx, db, userID, pageID, op.ClientID)
			if ferr != nil {
				return ServerEvent{}, SpliceReject{}, false, ferr
			}
			if existing != nil {
				return upsertEvent(op.OpID, *existing), SpliceReject{}, true, nil
			}
		}
		return ServerEvent{}, SpliceReject{}, false, err
	}
	return upsertEvent(op.OpID, row), SpliceReject{}, true, nil
}

func applySpliceOp(ctx context.Context, db DB, userID, pageID int64, op *ClientOp) (ServerEvent, SpliceReject, bool, error) {
	row, err := findOwned(ctx, db, userID, pageID, op.ID, op.ClientID)
	if err != nil {
		return ServerEvent{}, SpliceReject{}, false, err
	}
	if row == nil {
		return deleteEvent(op.OpID, op.ID, op.ClientID), SpliceReject{}, true, nil
	}
	if row.TitleRev != op.Rev {
		return ServerEvent{}, SpliceReject{OpID: op.OpID, Todo: todoJSONFrom(*row)}, false, nil
	}
	title := ApplySplice(row.Title, op.Index, op.Delete, op.Insert)
	now := time.Now().UTC()
	updated, err := updateTodo(ctx, db, row.ID, userID, func() (string, []any) {
		return `title = $1, title_rev = $2, updated_at = $3`, []any{title, op.Rev + 1, now}
	})
	if err != nil {
		return ServerEvent{}, SpliceReject{}, false, err
	}
	return spliceEvent(op.OpID, updated, op.Index, op.Delete, op.Insert), SpliceReject{}, true, nil
}

func applyChecked(ctx context.Context, db DB, userID, pageID int64, op *ClientOp) (ServerEvent, SpliceReject, bool, error) {
	row, err := findOwned(ctx, db, userID, pageID, op.ID, op.ClientID)
	if err != nil {
		return ServerEvent{}, SpliceReject{}, false, err
	}
	if row == nil {
		return deleteEvent(op.OpID, op.ID, op.ClientID), SpliceReject{}, true, nil
	}
	now := time.Now().UTC()
	updated, err := updateTodo(ctx, db, row.ID, userID, func() (string, []any) {
		return `checked = $1, updated_at = $2`, []any{op.Checked, now}
	})
	if err != nil {
		return ServerEvent{}, SpliceReject{}, false, err
	}
	return upsertEvent(op.OpID, updated), SpliceReject{}, true, nil
}

func applyDelete(ctx context.Context, db DB, userID, pageID int64, op *ClientOp) (ServerEvent, SpliceReject, bool, error) {
	row, err := findOwned(ctx, db, userID, pageID, op.ID, op.ClientID)
	if err != nil {
		return ServerEvent{}, SpliceReject{}, false, err
	}
	if row == nil {
		return deleteEvent(op.OpID, op.ID, op.ClientID), SpliceReject{}, true, nil
	}
	event := deleteEvent(op.OpID, &row.ID, deref(row.ClientID))
	_, err = db.Exec(ctx, `DELETE FROM todo.todos WHERE id = $1 AND user_id = $2`, row.ID, userID)
	if err != nil {
		return ServerEvent{}, SpliceReject{}, false, err
	}
	return event, SpliceReject{}, true, nil
}

func applyMove(ctx context.Context, db DB, userID, pageID int64, op *ClientOp) (ServerEvent, SpliceReject, bool, error) {
	target, err := findOwned(ctx, db, userID, pageID, op.ID, op.ClientID)
	if err != nil {
		return ServerEvent{}, SpliceReject{}, false, err
	}
	if target == nil {
		return deleteEvent(op.OpID, op.ID, op.ClientID), SpliceReject{}, true, nil
	}
	rows, err := ownedTodos(ctx, db, userID, pageID)
	if err != nil {
		return ServerEvent{}, SpliceReject{}, false, err
	}
	from := -1
	for i := range rows {
		if rows[i].ID == target.ID {
			from = i
			break
		}
	}
	if from < 0 {
		return deleteEvent(op.OpID, &target.ID, deref(target.ClientID)), SpliceReject{}, true, nil
	}
	row := rows[from]
	rows = append(rows[:from], rows[from+1:]...)
	dest := int(op.Index)
	if dest > len(rows) {
		dest = len(rows)
	}
	rows = append(rows, Item{})
	copy(rows[dest+1:], rows[dest:])
	rows[dest] = row
	now := time.Now().UTC()
	for i := range rows {
		ord := int64(i)
		if rows[i].Order == ord {
			continue
		}
		if _, err := db.Exec(ctx, `UPDATE todo.todos SET sort_order = $1, updated_at = $2 WHERE id = $3 AND user_id = $4`, ord, now, rows[i].ID, userID); err != nil {
			return ServerEvent{}, SpliceReject{}, false, err
		}
	}
	index := uint32(math.MaxUint32)
	if dest >= 0 && dest <= int(math.MaxUint32) {
		index = uint32(dest)
	}
	return moveEvent(op.OpID, target.ID, deref(target.ClientID), index), SpliceReject{}, true, nil
}

// ApplySplice deletes deleteCount Unicode scalars at index, then inserts insert.
// Indexes past the end land at the end. Deletes that run past the end stop at the end.
func ApplySplice(title string, index, deleteCount uint32, insert string) string {
	chars := []rune(title)
	start := int(index)
	if start > len(chars) {
		start = len(chars)
	}
	remove := int(deleteCount)
	if remove > len(chars)-start {
		remove = len(chars) - start
	}
	repl := []rune(insert)
	out := make([]rune, 0, len(chars)-remove+len(repl))
	out = append(out, chars[:start]...)
	out = append(out, repl...)
	out = append(out, chars[start+remove:]...)
	return string(out)
}

// ensureClientID backfills a UUID client_id for legacy rows missing one during snapshot load.
func ensureClientID(ctx context.Context, db DB, row Item) (Item, error) {
	if row.ClientID != nil && *row.ClientID != "" {
		return row, nil
	}
	id := uuid.NewString()
	return updateTodo(ctx, db, row.ID, row.UserID, func() (string, []any) {
		return `client_id = $1`, []any{id}
	})
}

func upsertEvent(opID string, row Item) ServerEvent {
	todo := todoJSONFrom(row)
	return ServerEvent{kind: "upsert", opID: opID, todo: &todo}
}

func deleteEvent(opID string, id *int64, clientID string) ServerEvent {
	if id != nil && *id <= 0 {
		id = nil
	}
	return ServerEvent{kind: "delete", opID: opID, id: id, clientID: clientID}
}

func spliceEvent(opID string, row Item, index, deleteCount uint32, insert string) ServerEvent {
	return ServerEvent{
		kind:     "splice_title",
		opID:     opID,
		id:       &row.ID,
		clientID: deref(row.ClientID),
		rev:      row.TitleRev,
		index:    index,
		deleteN:  deleteCount,
		insert:   insert,
		hasIndex: true,
	}
}

func moveEvent(opID string, id int64, clientID string, index uint32) ServerEvent {
	return ServerEvent{
		kind:     "move",
		opID:     opID,
		id:       &id,
		clientID: clientID,
		index:    index,
		hasIndex: true,
	}
}

func todoJSONFrom(row Item) TodoJSON {
	return TodoJSON{
		ID:        row.ID,
		ClientID:  deref(row.ClientID),
		Title:     row.Title,
		Checked:   row.Checked,
		Rev:       row.TitleRev,
		Order:     row.Order,
		UpdatedAt: row.UpdatedAt,
	}
}

// FindVisiblePage returns the page when userID created it.
func FindVisiblePage(ctx context.Context, db DB, userID, pageID int64) (*Page, error) {
	var page Page
	err := db.QueryRow(ctx, `
		SELECT id, created_at, updated_at, title, created_by_id
		FROM todo.todo_pages
		WHERE id = $1 AND created_by_id = $2`, pageID, userID).Scan(
		&page.ID, &page.CreatedAt, &page.UpdatedAt, &page.Title, &page.CreatedByID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &page, nil
}

func ownedTodos(ctx context.Context, db DB, userID, pageID int64) ([]Item, error) {
	rows, err := db.Query(ctx, `
		SELECT t.id, t.created_at, t.updated_at, t.user_id, t.checked, t.title, t.title_rev, t.client_id, t.todo_page_id, t.sort_order
		FROM todo.todos t
		JOIN todo.todo_pages p ON p.id = t.todo_page_id
		WHERE t.user_id = $1 AND t.todo_page_id = $2 AND p.created_by_id = $1
		ORDER BY t.sort_order ASC, t.id ASC`, userID, pageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// nextOrder returns one past the highest sort_order on the page, saturating at math.MaxInt64.
func nextOrder(ctx context.Context, db DB, userID, pageID int64) (int64, error) {
	var order *int64
	err := db.QueryRow(ctx, `
		SELECT t.sort_order
		FROM todo.todos t
		JOIN todo.todo_pages p ON p.id = t.todo_page_id
		WHERE t.user_id = $1 AND t.todo_page_id = $2 AND p.created_by_id = $1
		ORDER BY t.sort_order DESC
		LIMIT 1`, userID, pageID).Scan(&order)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if order == nil {
		return 0, nil
	}
	if *order == math.MaxInt64 {
		return *order, nil
	}
	return *order + 1, nil
}

func findByClientID(ctx context.Context, db DB, userID, pageID int64, clientID string) (*Item, error) {
	rows, err := db.Query(ctx, `
		SELECT t.id, t.created_at, t.updated_at, t.user_id, t.checked, t.title, t.title_rev, t.client_id, t.todo_page_id, t.sort_order
		FROM todo.todos t
		JOIN todo.todo_pages p ON p.id = t.todo_page_id
		WHERE t.user_id = $1 AND t.todo_page_id = $2 AND p.created_by_id = $1 AND t.client_id = $3
		LIMIT 1`, userID, pageID, clientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	item, err := scanItem(rows)
	if err != nil {
		return nil, err
	}
	return &item, rows.Err()
}

// findOwned locates a todo item owned by userID on pageID, preferring client_id over id.
func findOwned(ctx context.Context, db DB, userID, pageID int64, id *int64, clientID string) (*Item, error) {
	if clientID != "" {
		row, err := findByClientID(ctx, db, userID, pageID, clientID)
		if err != nil || row != nil {
			return row, err
		}
	}
	if id == nil || *id <= 0 {
		return nil, nil
	}
	rows, err := db.Query(ctx, `
		SELECT t.id, t.created_at, t.updated_at, t.user_id, t.checked, t.title, t.title_rev, t.client_id, t.todo_page_id, t.sort_order
		FROM todo.todos t
		JOIN todo.todo_pages p ON p.id = t.todo_page_id
		WHERE t.user_id = $1 AND t.todo_page_id = $2 AND p.created_by_id = $1 AND t.id = $3
		LIMIT 1`, userID, pageID, *id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	item, err := scanItem(rows)
	if err != nil {
		return nil, err
	}
	return &item, rows.Err()
}

func insertTodo(ctx context.Context, db DB, item Item) (Item, error) {
	var out Item
	err := db.QueryRow(ctx, `
		INSERT INTO todo.todos (created_at, updated_at, user_id, checked, title, title_rev, client_id, todo_page_id, sort_order)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, created_at, updated_at, user_id, checked, title, title_rev, client_id, todo_page_id, sort_order`,
		item.CreatedAt, item.UpdatedAt, item.UserID, item.Checked, item.Title, item.TitleRev, item.ClientID, item.TodoPageID, item.Order,
	).Scan(&out.ID, &out.CreatedAt, &out.UpdatedAt, &out.UserID, &out.Checked, &out.Title, &out.TitleRev, &out.ClientID, &out.TodoPageID, &out.Order)
	return out, err
}

func updateTodo(ctx context.Context, db DB, id, userID int64, set func() (string, []any)) (Item, error) {
	assign, args := set()
	args = append(args, id, userID)
	idPos := len(args) - 1
	userPos := len(args)
	var out Item
	err := db.QueryRow(ctx, fmt.Sprintf(`
		UPDATE todo.todos SET %s
		WHERE id = $%d AND user_id = $%d
		RETURNING id, created_at, updated_at, user_id, checked, title, title_rev, client_id, todo_page_id, sort_order`,
		assign, idPos, userPos), args...).Scan(
		&out.ID, &out.CreatedAt, &out.UpdatedAt, &out.UserID, &out.Checked, &out.Title, &out.TitleRev, &out.ClientID, &out.TodoPageID, &out.Order,
	)
	return out, err
}

func scanItem(row pgx.Row) (Item, error) {
	var item Item
	err := row.Scan(&item.ID, &item.CreatedAt, &item.UpdatedAt, &item.UserID, &item.Checked, &item.Title, &item.TitleRev, &item.ClientID, &item.TodoPageID, &item.Order)
	return item, err
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// MarshalJSON encodes the event as a tagged JSON object for the checklist WebSocket protocol.
func (e ServerEvent) MarshalJSON() ([]byte, error) {
	switch e.kind {
	case "upsert":
		body := struct {
			Type string    `json:"type"`
			OpID string    `json:"op_id,omitempty"`
			Todo *TodoJSON `json:"todo"`
		}{Type: "upsert", OpID: e.opID, Todo: e.todo}
		return json.Marshal(body)
	case "delete":
		body := struct {
			Type     string `json:"type"`
			OpID     string `json:"op_id,omitempty"`
			ID       *int64 `json:"id,omitempty"`
			ClientID string `json:"client_id,omitempty"`
		}{Type: "delete", OpID: e.opID, ID: e.id, ClientID: e.clientID}
		return json.Marshal(body)
	case "splice_title":
		body := struct {
			Type     string `json:"type"`
			OpID     string `json:"op_id,omitempty"`
			ID       int64  `json:"id"`
			ClientID string `json:"client_id"`
			Rev      int64  `json:"rev"`
			Index    uint32 `json:"index"`
			Delete   uint32 `json:"delete"`
			Insert   string `json:"insert"`
		}{Type: "splice_title", OpID: e.opID, ClientID: e.clientID, Rev: e.rev, Index: e.index, Delete: e.deleteN, Insert: e.insert}
		if e.id != nil {
			body.ID = *e.id
		}
		return json.Marshal(body)
	case "move":
		body := struct {
			Type     string `json:"type"`
			OpID     string `json:"op_id,omitempty"`
			ID       int64  `json:"id"`
			ClientID string `json:"client_id"`
			Index    uint32 `json:"index"`
		}{Type: "move", OpID: e.opID, ClientID: e.clientID, Index: e.index}
		if e.id != nil {
			body.ID = *e.id
		}
		return json.Marshal(body)
	default:
		return nil, fmt.Errorf("unknown todo event %q", e.kind)
	}
}
