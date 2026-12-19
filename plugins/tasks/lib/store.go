package lib

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func poolFrom(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("pg pool not found")
	}
	return pool, nil
}

type statusRow struct {
	ID    int64
	Name  string
	Color int32
}

type taskRow struct {
	ID           int64
	Title        string
	Description  string
	CreatedByID  int64
	AssignedToID int64
	Assignee     string
	StatusID     int64
	Status       string
	Color        int32
	Priority     int32
	Due          time.Time
	Path         string
}

func (t taskRow) parentID() int64 { return parentIDFromPath(t.Path) }

func (t taskRow) snapshot() taskSnapshot {
	return taskSnapshot{
		Title: t.Title, Description: t.Description, AssignedToID: t.AssignedToID,
		StatusID: t.StatusID, ParentID: t.parentID(), Priority: t.Priority, Due: t.Due,
	}
}

type taskWrite struct {
	Title           string
	Description     string
	CreatedByID     int64
	AssignedToID    int64
	StatusID        int64
	ParentID        int64
	Priority        int32
	Due             time.Time
	AttachmentIDs   []int64
	SyncAttachments bool
}

// TaskUpdate is one row of tasks.task_updates.
type TaskUpdate struct {
	ID          int64
	CreatedAt   *time.Time
	UpdatedAt   *time.Time
	TaskID      int64
	CreatedByID int64
	Datetime    time.Time
	Description string
}

// TaskUpdateWrite carries validated fields for creating or updating a task update.
type TaskUpdateWrite struct {
	TaskID      int64
	CreatedByID int64
	// Datetime defaults to time.Now().UTC() when zero.
	Datetime    time.Time
	Description string
}

type logRow struct {
	ID                     int64
	TaskID                 int64
	PeriodicTaskInstanceID int64
	Description            string
	At                     time.Time
}

type periodicRow struct {
	ID           int64
	Title        string
	Description  string
	AssignedToID int64
	Assignee     string
	StatusID     int64
	Status       string
	Color        int32
	ParentID     int64
	ParentTitle  string
	Priority     int32
	Due          time.Time
	Frequency    int64
	LastAdded    time.Time
}

type periodicInstanceRow struct {
	ID             int64
	PeriodicTaskID int64
	PeriodicTitle  string
	Title          string
	Description    string
	AssignedToID   int64
	Assignee       string
	StatusID       int64
	Status         string
	Color          int32
	ParentID       int64
	ParentTitle    string
	Priority       int32
	Due            time.Time
}

func (p periodicInstanceRow) snapshot() taskSnapshot {
	return taskSnapshot{
		Title: p.Title, Description: p.Description, AssignedToID: p.AssignedToID,
		StatusID: p.StatusID, ParentID: p.ParentID, Priority: p.Priority, Due: p.Due,
	}
}

type periodicInstanceWrite struct {
	PeriodicTaskID int64
	Title          string
	Description    string
	AssignedToID   int64
	StatusID       int64
	ParentID       int64
	Priority       int32
	Due            time.Time
}

type periodicInstanceListPage struct {
	Rows  []periodicInstanceRow
	Total int
}

type listPage struct {
	Rows  []taskRow
	Total int
}

func findStatusByName(ctx context.Context, q querier, name string) (statusRow, error) {
	var row statusRow
	err := q.QueryRow(ctx, `SELECT id, name, color FROM tasks.task_statuses WHERE name = $1`, name).Scan(&row.ID, &row.Name, &row.Color)
	if errors.Is(err, pgx.ErrNoRows) {
		return statusRow{}, NotFoundError{Message: "status not found"}
	}
	if err != nil {
		return statusRow{}, err
	}
	return row, nil
}

func findStatus(ctx context.Context, q querier, id int64) (statusRow, error) {
	var row statusRow
	err := q.QueryRow(ctx, `SELECT id, name, color FROM tasks.task_statuses WHERE id = $1`, id).Scan(&row.ID, &row.Name, &row.Color)
	if errors.Is(err, pgx.ErrNoRows) {
		return statusRow{}, NotFoundError{Message: "status not found"}
	}
	if err != nil {
		return statusRow{}, err
	}
	return row, nil
}

func listStatuses(ctx context.Context, q querier) ([]statusRow, error) {
	rows, err := q.Query(ctx, `SELECT id, name, color FROM tasks.task_statuses ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []statusRow
	for rows.Next() {
		var row statusRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Color); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func userExists(ctx context.Context, q querier, id int64) (string, string, error) {
	var name, tz string
	err := q.QueryRow(ctx, `SELECT name, timezone FROM users.users WHERE id = $1`, id).Scan(&name, &tz)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ValidationError{Message: "assignee not found"}
	}
	if err != nil {
		return "", "", err
	}
	return name, tz, nil
}

func findTask(ctx context.Context, q querier, id int64) (taskRow, error) {
	const sql = `SELECT t.id, t.title, t.description, COALESCE(t.created_by_id, 0), t.assigned_to_id, COALESCE(u.name, ''),
		t.status_id, COALESCE(s.name, ''), COALESCE(s.color, 0), t.priority, t.due_datetime, t.path::text
		FROM tasks.tasks t
		LEFT JOIN users.users u ON u.id = t.assigned_to_id
		LEFT JOIN tasks.task_statuses s ON s.id = t.status_id
		WHERE t.id = $1`
	var row taskRow
	err := q.QueryRow(ctx, sql, id).Scan(&row.ID, &row.Title, &row.Description, &row.CreatedByID, &row.AssignedToID, &row.Assignee,
		&row.StatusID, &row.Status, &row.Color, &row.Priority, &row.Due, &row.Path)
	if errors.Is(err, pgx.ErrNoRows) {
		return taskRow{}, NotFoundError{Message: "task not found"}
	}
	if err != nil {
		return taskRow{}, err
	}
	return row, nil
}

func taskVisible(actor usersLib.Actor, row taskRow) bool {
	return seesEveryTask(actor) || actor.UserID == row.AssignedToID || (row.CreatedByID > 0 && actor.UserID == row.CreatedByID)
}

func loadTaskVisible(ctx context.Context, q querier, actor usersLib.Actor, id int64) (taskRow, error) {
	row, err := findTask(ctx, q, id)
	if err != nil {
		return taskRow{}, err
	}
	if !taskVisible(actor, row) {
		return taskRow{}, NotFoundError{Message: "task not found"}
	}
	return row, nil
}

func listTasks(ctx context.Context, q querier, pool *pgxpool.Pool, actor usersLib.Actor, assignee int64, lucene, parentPath, excludePath, sortKey string, ancestors bool, limit, offset int, search func(context.Context, *pgxpool.Pool, string) (string, []any, error)) (listPage, error) {
	where := make([]string, 0, 4)
	args := make([]any, 0, 6)
	next := 1
	if !seesEveryTask(actor) {
		where = append(where, fmt.Sprintf("(t.assigned_to_id = $%d OR t.created_by_id = $%d)", next, next))
		args = append(args, actor.UserID)
		next++
	} else if assignee > 0 {
		where = append(where, fmt.Sprintf("t.assigned_to_id = $%d", next))
		args = append(args, assignee)
		next++
	}
	if parentPath != "" {
		where = append(where, fmt.Sprintf("t.path <@ $%d::public.ltree AND t.path <> $%d::public.ltree", next, next))
		args = append(args, parentPath)
		next++
	}
	if excludePath != "" {
		where = append(where, fmt.Sprintf("NOT (t.path <@ $%d::public.ltree)", next))
		args = append(args, excludePath)
		next++
	}
	if strings.TrimSpace(lucene) != "" && search != nil {
		subSQL, subArgs, err := search(ctx, pool, lucene)
		if err != nil {
			return listPage{}, ValidationError{Message: fmt.Sprintf("invalid search: %v", err)}
		}
		where = append(where, "t.id IN ("+shiftPlaceholders(subSQL, next-1)+")")
		args = append(args, subArgs...)
		next += len(subArgs)
	}
	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}
	matched, err := scanTasks(ctx, q, `SELECT t.id, t.title, t.description, COALESCE(t.created_by_id, 0), t.assigned_to_id, COALESCE(u.name, ''),
		t.status_id, COALESCE(s.name, ''), COALESCE(s.color, 0), t.priority, t.due_datetime, t.path::text
		FROM tasks.tasks t
		LEFT JOIN users.users u ON u.id = t.assigned_to_id
		LEFT JOIN tasks.task_statuses s ON s.id = t.status_id`+clause, args...)
	if err != nil {
		return listPage{}, err
	}
	if ancestors {
		have := map[string]struct{}{}
		paths := make([]string, 0, len(matched))
		for _, row := range matched {
			have[row.Path] = struct{}{}
			paths = append(paths, row.Path)
		}
		var missing []string
		for _, path := range includeAncestors(paths) {
			if _, ok := have[path]; !ok {
				missing = append(missing, path)
			}
		}
		if len(missing) > 0 {
			extra, err := tasksByPaths(ctx, q, actor, missing)
			if err != nil {
				return listPage{}, err
			}
			matched = append(matched, extra...)
		}
	}
	if ancestors && sortKey == "" {
		sortTaskRows(matched, "")
	} else {
		sortTaskRows(matched, sortKey)
	}
	total := len(matched)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if limit <= 0 || end > total {
		end = total
	}
	return listPage{Rows: matched[offset:end], Total: total}, nil
}

func scanTasks(ctx context.Context, q querier, sql string, args ...any) ([]taskRow, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []taskRow
	for rows.Next() {
		var row taskRow
		if err := rows.Scan(&row.ID, &row.Title, &row.Description, &row.CreatedByID, &row.AssignedToID, &row.Assignee,
			&row.StatusID, &row.Status, &row.Color, &row.Priority, &row.Due, &row.Path); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func sortTaskRows(rows []taskRow, sortKey string) {
	desc := strings.HasPrefix(sortKey, "-")
	key := strings.TrimPrefix(sortKey, "-")
	for i := 1; i < len(rows); i++ {
		j := i
		for j > 0 && taskBefore(rows[j], rows[j-1], key, desc) {
			rows[j], rows[j-1] = rows[j-1], rows[j]
			j--
		}
	}
}

func taskBefore(a, b taskRow, key string, desc bool) bool {
	cmp := 0
	switch key {
	case "title":
		cmp = strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	case "status":
		cmp = strings.Compare(strings.ToLower(a.Status), strings.ToLower(b.Status))
	case "assignee":
		cmp = strings.Compare(strings.ToLower(a.Assignee), strings.ToLower(b.Assignee))
	case "priority":
		switch {
		case a.Priority < b.Priority:
			cmp = -1
		case a.Priority > b.Priority:
			cmp = 1
		}
	case "due":
		cmp = a.Due.Compare(b.Due)
	default:
		cmp = comparePath(a.Path, b.Path)
	}
	if cmp == 0 {
		cmp = comparePath(a.Path, b.Path)
	}
	if desc {
		return cmp > 0
	}
	return cmp < 0
}

func tasksByPaths(ctx context.Context, q querier, actor usersLib.Actor, paths []string) ([]taskRow, error) {
	where := "t.path::text = ANY($1)"
	args := []any{paths}
	if !seesEveryTask(actor) {
		where += " AND (t.assigned_to_id = $2 OR t.created_by_id = $2)"
		args = append(args, actor.UserID)
	}
	rows, err := q.Query(ctx, `SELECT t.id, t.title, t.description, COALESCE(t.created_by_id, 0), t.assigned_to_id, COALESCE(u.name, ''),
		t.status_id, COALESCE(s.name, ''), COALESCE(s.color, 0), t.priority, t.due_datetime, t.path::text
		FROM tasks.tasks t
		LEFT JOIN users.users u ON u.id = t.assigned_to_id
		LEFT JOIN tasks.task_statuses s ON s.id = t.status_id
		WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byPath := map[string]taskRow{}
	for rows.Next() {
		var row taskRow
		if err := rows.Scan(&row.ID, &row.Title, &row.Description, &row.CreatedByID, &row.AssignedToID, &row.Assignee,
			&row.StatusID, &row.Status, &row.Color, &row.Priority, &row.Due, &row.Path); err != nil {
			return nil, err
		}
		byPath[row.Path] = row
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]taskRow, 0, len(paths))
	for _, path := range paths {
		if row, ok := byPath[path]; ok {
			out = append(out, row)
		}
	}
	return out, nil
}

func createTask(ctx context.Context, pool *pgxpool.Pool, fields taskWrite) (taskRow, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return taskRow{}, err
	}
	defer tx.Rollback(ctx)
	row, err := insertTaskTx(ctx, tx, fields)
	if err != nil {
		return taskRow{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return taskRow{}, err
	}
	return row, nil
}

func insertTaskTx(ctx context.Context, q querier, fields taskWrite) (taskRow, error) {
	if _, _, err := userExists(ctx, q, fields.AssignedToID); err != nil {
		return taskRow{}, err
	}
	if _, err := findStatus(ctx, q, fields.StatusID); err != nil {
		return taskRow{}, err
	}
	parentPath, err := parentPathFor(ctx, q, 0, "", fields.ParentID)
	if err != nil {
		return taskRow{}, err
	}
	var id int64
	if err := q.QueryRow(ctx, `SELECT nextval('tasks.tasks_id_seq')`).Scan(&id); err != nil {
		return taskRow{}, err
	}
	var createdBy any
	if fields.CreatedByID > 0 {
		createdBy = fields.CreatedByID
	}
	now := time.Now().UTC()
	path := joinPath(parentPath, id)
	_, err = q.Exec(ctx, `INSERT INTO tasks.tasks
		(id, created_at, updated_at, title, description, created_by_id, assigned_to_id, status_id, priority, due_datetime, path)
		VALUES ($1, $2, $2, $3, $4, $5, $6, $7, $8, $9, $10::public.ltree)`,
		id, now, fields.Title, fields.Description, createdBy, fields.AssignedToID, fields.StatusID, fields.Priority, fields.Due, path)
	if err != nil {
		return taskRow{}, err
	}
	if len(fields.AttachmentIDs) > 0 {
		if err := setTaskAttachments(ctx, q, id, fields.AttachmentIDs, now); err != nil {
			return taskRow{}, err
		}
	}
	return findTask(ctx, q, id)
}

func parentPathFor(ctx context.Context, q querier, taskID int64, taskPath string, parentID int64) (string, error) {
	if parentID <= 0 {
		return "", nil
	}
	if taskID > 0 && parentID == taskID {
		return "", ValidationError{Message: "a task cannot be its own parent"}
	}
	parent, err := findTask(ctx, q, parentID)
	if err != nil {
		if _, ok := errors.AsType[NotFoundError](err); ok {
			return "", ValidationError{Message: "parent task not found"}
		}
		return "", err
	}
	if taskPath != "" && pathCycles(taskPath, parent.Path) {
		return "", ValidationError{Message: "parent cannot be a subtask of this task"}
	}
	return parent.Path, nil
}

func updateTask(ctx context.Context, pool *pgxpool.Pool, actor usersLib.Actor, id int64, fields taskWrite) (taskRow, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return taskRow{}, err
	}
	defer tx.Rollback(ctx)
	existing, err := loadTaskVisible(ctx, tx, actor, id)
	if err != nil {
		return taskRow{}, err
	}
	if _, _, err := userExists(ctx, tx, fields.AssignedToID); err != nil {
		return taskRow{}, err
	}
	if _, err := findStatus(ctx, tx, fields.StatusID); err != nil {
		return taskRow{}, err
	}
	parentPath, err := parentPathFor(ctx, tx, existing.ID, existing.Path, fields.ParentID)
	if err != nil {
		return taskRow{}, err
	}
	now := time.Now().UTC()
	if fields.ParentID != existing.parentID() {
		if err := moveSubtree(ctx, tx, existing.Path, parentPath, now); err != nil {
			return taskRow{}, err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE tasks.tasks SET updated_at = $2, title = $3, description = $4,
		assigned_to_id = $5, status_id = $6, priority = $7, due_datetime = $8 WHERE id = $1`,
		id, now, fields.Title, fields.Description, fields.AssignedToID, fields.StatusID, fields.Priority, fields.Due)
	if err != nil {
		return taskRow{}, err
	}
	if fields.SyncAttachments {
		if err := setTaskAttachments(ctx, tx, id, fields.AttachmentIDs, now); err != nil {
			return taskRow{}, err
		}
	}
	saved, err := findTask(ctx, tx, id)
	if err != nil {
		return taskRow{}, err
	}
	if err := logTaskUpdate(ctx, tx, actor, existing, saved, now); err != nil {
		return taskRow{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return taskRow{}, err
	}
	return saved, nil
}

func moveSubtree(ctx context.Context, q querier, oldPath, newParent string, now time.Time) error {
	var sql string
	var args []any
	if newParent == "" {
		sql = `UPDATE tasks.tasks
			SET path = public.subpath(path, public.nlevel($1::public.ltree) - 1), updated_at = $2
			WHERE path <@ $1::public.ltree`
		args = []any{oldPath, now}
	} else {
		sql = `UPDATE tasks.tasks
			SET path = $2::public.ltree || public.subpath(path, public.nlevel($1::public.ltree) - 1), updated_at = $3
			WHERE path <@ $1::public.ltree`
		args = []any{oldPath, newParent, now}
	}
	_, err := q.Exec(ctx, sql, args...)
	return err
}

func buildChangeLabels(ctx context.Context, q querier, before, after taskSnapshot) changeLabels {
	assignedBefore, tzBefore, _ := userExists(ctx, q, before.AssignedToID)
	assignedAfter, tzAfter, _ := userExists(ctx, q, after.AssignedToID)
	statusBefore, _ := findStatus(ctx, q, before.StatusID)
	statusAfter, _ := findStatus(ctx, q, after.StatusID)
	parentBefore := ""
	parentAfter := ""
	if before.ParentID > 0 {
		if row, err := findTask(ctx, q, before.ParentID); err == nil {
			parentBefore = row.Title
		}
	}
	if after.ParentID > 0 {
		if row, err := findTask(ctx, q, after.ParentID); err == nil {
			parentAfter = row.Title
		}
	}
	tz := tzAfter
	if tz == "" {
		tz = tzBefore
	}
	return changeLabels{
		AssignedBefore: labelOrID(assignedBefore, before.AssignedToID),
		AssignedAfter:  labelOrID(assignedAfter, after.AssignedToID),
		StatusBefore:   labelOrID(statusBefore.Name, before.StatusID),
		StatusAfter:    labelOrID(statusAfter.Name, after.StatusID),
		DueBefore:      formatInZone(before.Due, tz),
		DueAfter:       formatInZone(after.Due, tz),
		ParentBefore:   parentChangeLabel(parentBefore, before.ParentID),
		ParentAfter:    parentChangeLabel(parentAfter, after.ParentID),
	}
}

func logTaskUpdate(ctx context.Context, q querier, actor usersLib.Actor, before, after taskRow, now time.Time) error {
	b, a := before.snapshot(), after.snapshot()
	summary := summarizeTaskChanges(b, a, buildChangeLabels(ctx, q, b, a))
	if summary == "" {
		return nil
	}
	return appendTaskLog(ctx, q, after.ID, summary, now)
}

func logPeriodicInstanceUpdate(ctx context.Context, q querier, before, after periodicInstanceRow, now time.Time) error {
	b, a := before.snapshot(), after.snapshot()
	summary := summarizeTaskChanges(b, a, buildChangeLabels(ctx, q, b, a))
	if summary == "" {
		return nil
	}
	return appendPeriodicInstanceLog(ctx, q, after.ID, summary, now)
}

func formatInZone(at time.Time, tz string) string {
	loc := time.UTC
	if tz != "" {
		if loaded, err := time.LoadLocation(tz); err == nil {
			loc = loaded
		}
	}
	return at.In(loc).Format("2006-01-02 15:04")
}

func appendTaskLog(ctx context.Context, q querier, taskID int64, description string, at time.Time) error {
	now := time.Now().UTC()
	_, err := q.Exec(ctx, `INSERT INTO tasks.task_logs (created_at, updated_at, task_id, description, datetime)
		VALUES ($1, $1, $2, $3, $4)`, now, taskID, description, at)
	return err
}

func appendPeriodicInstanceLog(ctx context.Context, q querier, instanceID int64, description string, at time.Time) error {
	now := time.Now().UTC()
	_, err := q.Exec(ctx, `INSERT INTO tasks.task_logs (created_at, updated_at, periodic_task_instance_id, description, datetime)
		VALUES ($1, $1, $2, $3, $4)`, now, instanceID, description, at)
	return err
}

func getTaskAttachments(ctx context.Context, q querier, taskID int64) ([]int64, error) {
	rows, err := q.Query(ctx, `SELECT v_node_id FROM tasks.task_attachments WHERE task_id = $1 ORDER BY id ASC`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func setTaskAttachments(ctx context.Context, q querier, taskID int64, vnodeIDs []int64, now time.Time) error {
	if _, err := q.Exec(ctx, `DELETE FROM tasks.task_attachments WHERE task_id = $1`, taskID); err != nil {
		return err
	}
	seen := make(map[int64]struct{}, len(vnodeIDs))
	for _, vnodeID := range vnodeIDs {
		if vnodeID <= 0 {
			continue
		}
		if _, ok := seen[vnodeID]; ok {
			continue
		}
		seen[vnodeID] = struct{}{}
		if _, err := q.Exec(ctx, `INSERT INTO tasks.task_attachments (created_at, updated_at, task_id, v_node_id)
			VALUES ($1, $1, $2, $3) ON CONFLICT (task_id, v_node_id) DO NOTHING`, now, taskID, vnodeID); err != nil {
			return err
		}
	}
	return nil
}

// deleteTask promotes every direct child subtree by stripping the deleted node's
// ltree prefix before removing the row.
func deleteTask(ctx context.Context, pool *pgxpool.Pool, actor usersLib.Actor, id int64) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	existing, err := loadTaskVisible(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	_, err = tx.Exec(ctx, `UPDATE tasks.tasks
		SET path = public.subpath(path, public.nlevel($1::public.ltree)), updated_at = $2
		WHERE path <@ $1::public.ltree AND path <> $1::public.ltree`, existing.Path, now)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM tasks.tasks WHERE id = $1`, existing.ID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func insertStatus(ctx context.Context, q querier, name string, color int32) (statusRow, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return statusRow{}, ValidationError{Message: "name is required"}
	}
	if color < 0 || color > colorMask {
		return statusRow{}, ValidationError{Message: "color is invalid"}
	}
	now := time.Now().UTC()
	var id int64
	err := q.QueryRow(ctx, `INSERT INTO tasks.task_statuses (created_at, updated_at, name, color)
		VALUES ($1, $1, $2, $3) RETURNING id`, now, name, color).Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "uix_task_statuses_name") || strings.Contains(err.Error(), "duplicate") {
			return statusRow{}, ValidationError{Message: "a status with that name already exists"}
		}
		return statusRow{}, err
	}
	return findStatus(ctx, q, id)
}

func updateStatus(ctx context.Context, q querier, id int64, name string, color int32) (statusRow, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return statusRow{}, ValidationError{Message: "name is required"}
	}
	if color < 0 || color > colorMask {
		return statusRow{}, ValidationError{Message: "color is invalid"}
	}
	tag, err := q.Exec(ctx, `UPDATE tasks.task_statuses SET updated_at = $2, name = $3, color = $4 WHERE id = $1`,
		id, time.Now().UTC(), name, color)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "uix_task_statuses_name") {
			return statusRow{}, ValidationError{Message: "a status with that name already exists"}
		}
		return statusRow{}, err
	}
	if tag.RowsAffected() == 0 {
		return statusRow{}, NotFoundError{Message: "status not found"}
	}
	return findStatus(ctx, q, id)
}

func deleteStatus(ctx context.Context, q querier, id int64) error {
	tag, err := q.Exec(ctx, `DELETE FROM tasks.task_statuses WHERE id = $1`, id)
	if err != nil {
		if strings.Contains(err.Error(), "violates foreign key") || strings.Contains(err.Error(), "restrict") {
			return ValidationError{Message: "reassign tasks that use this status before deleting it"}
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: "status not found"}
	}
	return nil
}

func scanLogs(ctx context.Context, q querier, sql string, args ...any) ([]logRow, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []logRow
	for rows.Next() {
		var row logRow
		if err := rows.Scan(&row.ID, &row.TaskID, &row.PeriodicTaskInstanceID, &row.Description, &row.At); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func listLogs(ctx context.Context, q querier, taskID int64) ([]logRow, error) {
	return scanLogs(ctx, q, `SELECT id, COALESCE(task_id, 0), COALESCE(periodic_task_instance_id, 0), description, datetime
		FROM tasks.task_logs WHERE task_id = $1 ORDER BY datetime DESC, id DESC`, taskID)
}

func listInstanceLogs(ctx context.Context, q querier, instanceID int64) ([]logRow, error) {
	return scanLogs(ctx, q, `SELECT id, COALESCE(task_id, 0), COALESCE(periodic_task_instance_id, 0), description, datetime
		FROM tasks.task_logs WHERE periodic_task_instance_id = $1 ORDER BY datetime DESC, id DESC`, instanceID)
}

func findLog(ctx context.Context, q querier, id int64) (logRow, error) {
	var row logRow
	err := q.QueryRow(ctx, `SELECT id, COALESCE(task_id, 0), COALESCE(periodic_task_instance_id, 0), description, datetime
		FROM tasks.task_logs WHERE id = $1`, id).
		Scan(&row.ID, &row.TaskID, &row.PeriodicTaskInstanceID, &row.Description, &row.At)
	if errors.Is(err, pgx.ErrNoRows) {
		return logRow{}, NotFoundError{Message: "log not found"}
	}
	if err != nil {
		return logRow{}, err
	}
	return row, nil
}

func insertLog(ctx context.Context, q querier, taskID int64, description string, at time.Time) error {
	description = strings.TrimSpace(description)
	if description == "" {
		return ValidationError{Message: "description is required"}
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	return appendTaskLog(ctx, q, taskID, description, at)
}

func insertInstanceLog(ctx context.Context, q querier, instanceID int64, description string, at time.Time) error {
	description = strings.TrimSpace(description)
	if description == "" {
		return ValidationError{Message: "description is required"}
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	return appendPeriodicInstanceLog(ctx, q, instanceID, description, at)
}

func updateLog(ctx context.Context, q querier, id int64, description string, at time.Time) error {
	description = strings.TrimSpace(description)
	if description == "" {
		return ValidationError{Message: "description is required"}
	}
	tag, err := q.Exec(ctx, `UPDATE tasks.task_logs SET updated_at = $2, description = $3, datetime = $4 WHERE id = $1`,
		id, time.Now().UTC(), description, at)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: "log not found"}
	}
	return nil
}

func deleteLog(ctx context.Context, q querier, id int64) error {
	tag, err := q.Exec(ctx, `DELETE FROM tasks.task_logs WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: "log not found"}
	}
	return nil
}

func createTaskUpdate(ctx context.Context, pool *pgxpool.Pool, input TaskUpdateWrite) (TaskUpdate, error) {
	if input.TaskID <= 0 {
		return TaskUpdate{}, ValidationError{Message: "task not found"}
	}
	desc := strings.TrimSpace(input.Description)
	if desc == "" {
		return TaskUpdate{}, ValidationError{Message: "description is required"}
	}
	if input.CreatedByID <= 0 {
		return TaskUpdate{}, ValidationError{Message: "created by is required"}
	}
	dt := input.Datetime
	if dt.IsZero() {
		dt = time.Now().UTC()
	}
	now := time.Now().UTC()
	var u TaskUpdate
	err := pool.QueryRow(ctx,
		`INSERT INTO tasks.task_updates (created_at, updated_at, task_id, created_by_id, datetime, description)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING id, created_at, updated_at, task_id, created_by_id, datetime, description`,
		now, now, input.TaskID, input.CreatedByID, dt, desc,
	).Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt, &u.TaskID, &u.CreatedByID, &u.Datetime, &u.Description)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return TaskUpdate{}, ValidationError{Message: "invalid task or user"}
		}
		return TaskUpdate{}, err
	}
	return u, nil
}

func updateTaskUpdate(ctx context.Context, pool *pgxpool.Pool, updateID int64, input TaskUpdateWrite) (TaskUpdate, error) {
	if updateID <= 0 {
		return TaskUpdate{}, ValidationError{Message: "invalid task update id"}
	}
	if input.TaskID <= 0 {
		return TaskUpdate{}, ValidationError{Message: "task not found"}
	}
	desc := strings.TrimSpace(input.Description)
	if desc == "" {
		return TaskUpdate{}, ValidationError{Message: "description is required"}
	}
	if input.CreatedByID <= 0 {
		return TaskUpdate{}, ValidationError{Message: "created by is required"}
	}
	dt := input.Datetime
	if dt.IsZero() {
		dt = time.Now().UTC()
	}
	now := time.Now().UTC()
	var u TaskUpdate
	err := pool.QueryRow(ctx,
		`UPDATE tasks.task_updates
		 SET updated_at = $1, task_id = $2, created_by_id = $3, datetime = $4, description = $5
		 WHERE id = $6
		 RETURNING id, created_at, updated_at, task_id, created_by_id, datetime, description`,
		now, input.TaskID, input.CreatedByID, dt, desc, updateID,
	).Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt, &u.TaskID, &u.CreatedByID, &u.Datetime, &u.Description)
	if errors.Is(err, pgx.ErrNoRows) {
		return TaskUpdate{}, NotFoundError{Message: fmt.Sprintf("task update %d not found", updateID)}
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return TaskUpdate{}, ValidationError{Message: "invalid task or user"}
		}
		return TaskUpdate{}, err
	}
	return u, nil
}

func deleteTaskUpdate(ctx context.Context, pool *pgxpool.Pool, updateID int64) error {
	if updateID <= 0 {
		return ValidationError{Message: "invalid task update id"}
	}
	tag, err := pool.Exec(ctx, `DELETE FROM tasks.task_updates WHERE id = $1`, updateID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: fmt.Sprintf("task update %d not found", updateID)}
	}
	return nil
}

func getTaskUpdate(ctx context.Context, pool *pgxpool.Pool, updateID int64) (TaskUpdate, error) {
	if updateID <= 0 {
		return TaskUpdate{}, ValidationError{Message: "invalid task update id"}
	}
	var u TaskUpdate
	err := pool.QueryRow(ctx,
		`SELECT id, created_at, updated_at, task_id, created_by_id, datetime, description
		 FROM tasks.task_updates WHERE id = $1`,
		updateID,
	).Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt, &u.TaskID, &u.CreatedByID, &u.Datetime, &u.Description)
	if errors.Is(err, pgx.ErrNoRows) {
		return TaskUpdate{}, NotFoundError{Message: fmt.Sprintf("task update %d not found", updateID)}
	}
	return u, err
}

func listTaskUpdates(ctx context.Context, pool *pgxpool.Pool, taskID int64, limit int) ([]TaskUpdate, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := pool.Query(ctx,
		`SELECT id, created_at, updated_at, task_id, created_by_id, datetime, description
		 FROM tasks.task_updates WHERE task_id = $1 ORDER BY datetime DESC, id DESC LIMIT $2`,
		taskID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []TaskUpdate
	for rows.Next() {
		var u TaskUpdate
		if err := rows.Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt, &u.TaskID, &u.CreatedByID, &u.Datetime, &u.Description); err != nil {
			return nil, err
		}
		result = append(result, u)
	}
	return result, rows.Err()
}

func lookupUserNames(ctx context.Context, q querier, ids []int64) map[int64]string {
	out := make(map[int64]string, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	uniq := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			uniq = append(uniq, id)
		}
	}
	if len(uniq) == 0 {
		return out
	}
	rows, err := q.Query(ctx, `SELECT id, name FROM users.users WHERE id = ANY($1)`, uniq)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err == nil {
			out[id] = name
		}
	}
	return out
}

func listPeriodic(ctx context.Context, q querier, actor usersLib.Actor) ([]periodicRow, error) {
	sql := `SELECT p.id, p.title, p.description, p.assigned_to_id, COALESCE(u.name, ''),
		p.status_id, COALESCE(s.name, ''), COALESCE(s.color, 0), COALESCE(p.parent_id, 0), COALESCE(t.title, ''),
		p.priority, p.due_datetime, p.frequency, p.last_added_at
		FROM tasks.periodic_tasks p
		LEFT JOIN users.users u ON u.id = p.assigned_to_id
		LEFT JOIN tasks.task_statuses s ON s.id = p.status_id
		LEFT JOIN tasks.tasks t ON t.id = p.parent_id`
	args := []any{}
	if !seesEveryTask(actor) {
		sql += ` WHERE p.assigned_to_id = $1`
		args = append(args, actor.UserID)
	}
	sql += ` ORDER BY p.title, p.id`
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []periodicRow
	for rows.Next() {
		var row periodicRow
		if err := rows.Scan(&row.ID, &row.Title, &row.Description, &row.AssignedToID, &row.Assignee,
			&row.StatusID, &row.Status, &row.Color, &row.ParentID, &row.ParentTitle, &row.Priority, &row.Due, &row.Frequency, &row.LastAdded); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func findPeriodic(ctx context.Context, q querier, actor usersLib.Actor, id int64) (periodicRow, error) {
	rows, err := listPeriodic(ctx, q, actor)
	if err != nil {
		return periodicRow{}, err
	}
	for _, row := range rows {
		if row.ID == id {
			return row, nil
		}
	}
	// A hidden row and a missing row look the same to a scoped user.
	var exists int
	err = q.QueryRow(ctx, `SELECT 1 FROM tasks.periodic_tasks WHERE id = $1`, id).Scan(&exists)
	if errors.Is(err, pgx.ErrNoRows) || exists == 0 {
		return periodicRow{}, NotFoundError{Message: "periodic task not found"}
	}
	return periodicRow{}, NotFoundError{Message: "periodic task not found"}
}

type periodicWrite struct {
	Title        string
	Description  string
	AssignedToID int64
	StatusID     int64
	ParentID     int64
	Priority     int32
	Due          time.Time
	Frequency    int64
	LastAdded    time.Time
}

func savePeriodic(ctx context.Context, q querier, id int64, fields periodicWrite) (int64, error) {
	if strings.TrimSpace(fields.Title) == "" {
		return 0, ValidationError{Message: "title is required"}
	}
	if fields.Frequency < minFrequencyNS {
		return 0, ValidationError{Message: "frequency must be at least 1 second"}
	}
	if _, _, err := userExists(ctx, q, fields.AssignedToID); err != nil {
		return 0, err
	}
	if _, err := findStatus(ctx, q, fields.StatusID); err != nil {
		return 0, err
	}
	if fields.ParentID > 0 {
		if _, err := findTask(ctx, q, fields.ParentID); err != nil {
			if _, ok := errors.AsType[NotFoundError](err); ok {
				return 0, ValidationError{Message: "parent task not found"}
			}
			return 0, err
		}
	}
	now := time.Now().UTC()
	if fields.LastAdded.IsZero() {
		fields.LastAdded = now
	}
	var parent any
	if fields.ParentID > 0 {
		parent = fields.ParentID
	}
	if id == 0 {
		err := q.QueryRow(ctx, `INSERT INTO tasks.periodic_tasks
			(created_at, updated_at, title, description, assigned_to_id, status_id, parent_id, priority, due_datetime, frequency, last_added_at)
			VALUES ($1, $1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
			now, strings.TrimSpace(fields.Title), fields.Description, fields.AssignedToID, fields.StatusID, parent,
			fields.Priority, fields.Due, fields.Frequency, fields.LastAdded).Scan(&id)
		return id, err
	}
	tag, err := q.Exec(ctx, `UPDATE tasks.periodic_tasks SET updated_at = $2, title = $3, description = $4,
		assigned_to_id = $5, status_id = $6, parent_id = $7, priority = $8, due_datetime = $9, frequency = $10, last_added_at = $11
		WHERE id = $1`,
		id, now, strings.TrimSpace(fields.Title), fields.Description, fields.AssignedToID, fields.StatusID, parent,
		fields.Priority, fields.Due, fields.Frequency, fields.LastAdded)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() == 0 {
		return 0, NotFoundError{Message: "periodic task not found"}
	}
	return id, nil
}

func deletePeriodic(ctx context.Context, q querier, id int64) error {
	tag, err := q.Exec(ctx, `DELETE FROM tasks.periodic_tasks WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: "periodic task not found"}
	}
	return nil
}

const selectPeriodicInstanceSQL = `SELECT i.id, i.periodic_task_id, COALESCE(pt.title, ''),
	i.title, i.description, i.assigned_to_id, COALESCE(u.name, ''),
	i.status_id, COALESCE(s.name, ''), COALESCE(s.color, 0),
	COALESCE(i.parent_id, 0), COALESCE(p.title, ''),
	i.priority, i.due_datetime
	FROM tasks.periodic_task_instances i
	LEFT JOIN tasks.periodic_tasks pt ON pt.id = i.periodic_task_id
	LEFT JOIN users.users u ON u.id = i.assigned_to_id
	LEFT JOIN tasks.task_statuses s ON s.id = i.status_id
	LEFT JOIN tasks.tasks p ON p.id = i.parent_id`

func scanPeriodicInstance(row pgx.Row) (periodicInstanceRow, error) {
	var out periodicInstanceRow
	err := row.Scan(&out.ID, &out.PeriodicTaskID, &out.PeriodicTitle,
		&out.Title, &out.Description, &out.AssignedToID, &out.Assignee,
		&out.StatusID, &out.Status, &out.Color,
		&out.ParentID, &out.ParentTitle, &out.Priority, &out.Due)
	return out, err
}

func findPeriodicInstance(ctx context.Context, q querier, id int64) (periodicInstanceRow, error) {
	row, err := scanPeriodicInstance(q.QueryRow(ctx, selectPeriodicInstanceSQL+` WHERE i.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return periodicInstanceRow{}, NotFoundError{Message: "periodic task instance not found"}
	}
	if err != nil {
		return periodicInstanceRow{}, err
	}
	return row, nil
}

func periodicInstanceVisible(actor usersLib.Actor, row periodicInstanceRow) bool {
	return seesEveryTask(actor) || actor.UserID == row.AssignedToID
}

func loadPeriodicInstanceVisible(ctx context.Context, q querier, actor usersLib.Actor, id int64) (periodicInstanceRow, error) {
	row, err := findPeriodicInstance(ctx, q, id)
	if err != nil {
		return periodicInstanceRow{}, err
	}
	if !periodicInstanceVisible(actor, row) {
		return periodicInstanceRow{}, NotFoundError{Message: "periodic task instance not found"}
	}
	return row, nil
}

func listPeriodicInstances(ctx context.Context, q querier, pool *pgxpool.Pool, actor usersLib.Actor, periodicTaskID int64, lucene, sortKey string, limit, offset int, search func(context.Context, *pgxpool.Pool, string) (string, []any, error)) (periodicInstanceListPage, error) {
	where := make([]string, 0, 3)
	args := make([]any, 0, 4)
	next := 1
	if periodicTaskID > 0 {
		where = append(where, fmt.Sprintf("i.periodic_task_id = $%d", next))
		args = append(args, periodicTaskID)
		next++
	}
	if !seesEveryTask(actor) {
		where = append(where, fmt.Sprintf("i.assigned_to_id = $%d", next))
		args = append(args, actor.UserID)
		next++
	}
	if strings.TrimSpace(lucene) != "" && search != nil {
		subSQL, subArgs, err := search(ctx, pool, lucene)
		if err != nil {
			return periodicInstanceListPage{}, ValidationError{Message: fmt.Sprintf("invalid search: %v", err)}
		}
		where = append(where, "i.id IN ("+shiftPlaceholders(subSQL, next-1)+")")
		args = append(args, subArgs...)
		next += len(subArgs)
	}
	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}
	order := periodicInstanceOrderBy(sortKey)
	rows, err := q.Query(ctx, selectPeriodicInstanceSQL+clause+order, args...)
	if err != nil {
		return periodicInstanceListPage{}, err
	}
	defer rows.Close()
	var matched []periodicInstanceRow
	for rows.Next() {
		row, err := scanPeriodicInstance(rows)
		if err != nil {
			return periodicInstanceListPage{}, err
		}
		matched = append(matched, row)
	}
	if err := rows.Err(); err != nil {
		return periodicInstanceListPage{}, err
	}
	total := len(matched)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if limit <= 0 || end > total {
		end = total
	}
	return periodicInstanceListPage{Rows: matched[offset:end], Total: total}, nil
}

func periodicInstanceOrderBy(sortKey string) string {
	desc := strings.HasPrefix(sortKey, "-")
	key := strings.TrimPrefix(sortKey, "-")
	dir := "ASC"
	if desc {
		dir = "DESC"
	}
	switch key {
	case "title":
		return fmt.Sprintf(" ORDER BY LOWER(i.title) %s, i.id %s", dir, dir)
	case "status":
		return fmt.Sprintf(" ORDER BY LOWER(COALESCE(s.name, '')) %s, i.id %s", dir, dir)
	case "assignee":
		return fmt.Sprintf(" ORDER BY LOWER(COALESCE(u.name, '')) %s, i.id %s", dir, dir)
	case "priority":
		return fmt.Sprintf(" ORDER BY i.priority %s, i.id %s", dir, dir)
	case "due":
		return fmt.Sprintf(" ORDER BY i.due_datetime %s, i.id %s", dir, dir)
	default:
		return " ORDER BY i.due_datetime DESC, i.id DESC"
	}
}

func insertPeriodicInstanceTx(ctx context.Context, q querier, fields periodicInstanceWrite) (periodicInstanceRow, error) {
	if _, _, err := userExists(ctx, q, fields.AssignedToID); err != nil {
		return periodicInstanceRow{}, err
	}
	if _, err := findStatus(ctx, q, fields.StatusID); err != nil {
		return periodicInstanceRow{}, err
	}
	if fields.ParentID > 0 {
		if _, err := findTask(ctx, q, fields.ParentID); err != nil {
			if _, ok := errors.AsType[NotFoundError](err); ok {
				return periodicInstanceRow{}, ValidationError{Message: "parent task not found"}
			}
			return periodicInstanceRow{}, err
		}
	}
	var parent any
	if fields.ParentID > 0 {
		parent = fields.ParentID
	}
	now := time.Now().UTC()
	var id int64
	err := q.QueryRow(ctx, `INSERT INTO tasks.periodic_task_instances
		(created_at, updated_at, periodic_task_id, title, description, assigned_to_id, status_id, parent_id, priority, due_datetime)
		VALUES ($1, $1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		now, fields.PeriodicTaskID, fields.Title, fields.Description, fields.AssignedToID, fields.StatusID, parent, fields.Priority, fields.Due).Scan(&id)
	if err != nil {
		return periodicInstanceRow{}, err
	}
	return findPeriodicInstance(ctx, q, id)
}

func updatePeriodicInstance(ctx context.Context, pool *pgxpool.Pool, actor usersLib.Actor, id int64, fields periodicInstanceWrite) (periodicInstanceRow, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return periodicInstanceRow{}, err
	}
	defer tx.Rollback(ctx)
	existing, err := loadPeriodicInstanceVisible(ctx, tx, actor, id)
	if err != nil {
		return periodicInstanceRow{}, err
	}
	if _, _, err := userExists(ctx, tx, fields.AssignedToID); err != nil {
		return periodicInstanceRow{}, err
	}
	if _, err := findStatus(ctx, tx, fields.StatusID); err != nil {
		return periodicInstanceRow{}, err
	}
	if fields.ParentID > 0 {
		if _, err := findTask(ctx, tx, fields.ParentID); err != nil {
			if _, ok := errors.AsType[NotFoundError](err); ok {
				return periodicInstanceRow{}, ValidationError{Message: "parent task not found"}
			}
			return periodicInstanceRow{}, err
		}
	}
	var parent any
	if fields.ParentID > 0 {
		parent = fields.ParentID
	}
	now := time.Now().UTC()
	_, err = tx.Exec(ctx, `UPDATE tasks.periodic_task_instances SET updated_at = $2, title = $3, description = $4,
		assigned_to_id = $5, status_id = $6, parent_id = $7, priority = $8, due_datetime = $9 WHERE id = $1`,
		id, now, fields.Title, fields.Description, fields.AssignedToID, fields.StatusID, parent, fields.Priority, fields.Due)
	if err != nil {
		return periodicInstanceRow{}, err
	}
	saved, err := findPeriodicInstance(ctx, tx, id)
	if err != nil {
		return periodicInstanceRow{}, err
	}
	if err := logPeriodicInstanceUpdate(ctx, tx, existing, saved, now); err != nil {
		return periodicInstanceRow{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return periodicInstanceRow{}, err
	}
	return saved, nil
}

func deletePeriodicInstance(ctx context.Context, pool *pgxpool.Pool, actor usersLib.Actor, id int64) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	existing, err := loadPeriodicInstanceVisible(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM tasks.periodic_task_instances WHERE id = $1`, existing.ID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// shiftPlaceholders increments every PostgreSQL $N parameter reference by offset
// so a Lucene subquery can be embedded inside an outer WHERE clause.
func shiftPlaceholders(sql string, offset int) string {
	if offset == 0 {
		return sql
	}
	var b strings.Builder
	for i := 0; i < len(sql); i++ {
		if sql[i] == '$' && i+1 < len(sql) && sql[i+1] >= '0' && sql[i+1] <= '9' {
			j := i + 1
			for j < len(sql) && sql[j] >= '0' && sql[j] <= '9' {
				j++
			}
			n, err := strconv.Atoi(sql[i+1 : j])
			if err == nil {
				b.WriteByte('$')
				b.WriteString(strconv.Itoa(n + offset))
				i = j - 1
				continue
			}
		}
		b.WriteByte(sql[i])
	}
	return b.String()
}
