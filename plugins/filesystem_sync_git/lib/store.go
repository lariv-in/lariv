package lib

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	errNotFound      = errors.New("git sync not found")
	errInvalidSearch = errors.New("invalid search query")
	errConflict      = errors.New("this directory already has a git sync")
)

type listQuery struct {
	Query    string
	Sort     string
	Page     int
	PageSize int
}

type syncWrite struct {
	DirectoryVNodeID int64
	GitURL           string
	GitIdentifier    string
	Subpath          string
}

func mapWriteErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return errConflict
	}
	return err
}

func splitSort(raw string) (field, dir string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "directory_vnode_id", "DESC"
	}
	upper := strings.ToUpper(raw)
	switch {
	case strings.HasSuffix(upper, " DESC"):
		return strings.ToLower(strings.TrimSpace(raw[:len(raw)-5])), "DESC"
	case strings.HasSuffix(upper, " ASC"):
		return strings.ToLower(strings.TrimSpace(raw[:len(raw)-4])), "ASC"
	default:
		return strings.ToLower(raw), "ASC"
	}
}

func syncOrderField(label string) (string, bool) {
	switch label {
	case "git_url", "url":
		return "git_url", true
	case "git_identifier", "identifier":
		return "git_identifier", true
	case "subpath":
		return "subpath", true
	case "updated_at", "updated":
		return "updated_at", true
	default:
		return "", false
	}
}

func listGitSyncs(ctx context.Context, pool *pgxpool.Pool, app *core.App, q listQuery) ([]GitSync, int64, error) {
	m, err := syncModel(app)
	if err != nil {
		return nil, 0, err
	}
	var pred pgdb.Expr
	if strings.TrimSpace(q.Query) != "" {
		expr, err := m.EvaluateLucene(q.Query)
		if err != nil {
			return nil, 0, fmt.Errorf("%w: %s", errInvalidSearch, err)
		}
		pred = expr
	}
	idField, _ := m.Field("directory_vnode_id")
	countQ := m.Select(idField)
	if pred != nil {
		countQ = countQ.Where(pred)
	}
	countSQL, countArgs, err := countQ.SQL()
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM ("+countSQL+") AS matched", countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	cols := []string{"directory_vnode_id", "created_at", "updated_at", "git_url", "git_identifier", "last_synced_commit_hash", "subpath"}
	fields := make([]pgdb.ModelField, len(cols))
	for i, c := range cols {
		f, _ := m.Field(c)
		fields[i] = f
	}
	sortLabel, sortDir := splitSort(q.Sort)
	orderCol := "directory_vnode_id"
	if mapped, ok := syncOrderField(sortLabel); ok {
		orderCol = mapped
	} else {
		sortDir = "DESC"
	}
	orderF, _ := m.Field(orderCol)
	dir := pgdb.Asc
	if sortDir == "DESC" {
		dir = pgdb.Desc
	}
	page := max(q.Page, 1)
	size := webcomponents.ParsePageSize(strconv.Itoa(q.PageSize))
	dataQ := m.Select(fields...)
	if pred != nil {
		dataQ = dataQ.Where(pred)
	}
	sqlText, args, err := dataQ.OrderBy(orderF, dir).Limit(size).Offset((page - 1) * size).SQL()
	if err != nil {
		return nil, 0, err
	}
	rows, err := pool.Query(ctx, sqlText, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var items []GitSync
	for rows.Next() {
		var s GitSync
		if err := rows.Scan(&s.DirectoryVNodeID, &s.CreatedAt, &s.UpdatedAt, &s.GitURL, &s.GitIdentifier, &s.LastSyncedCommitHash, &s.Subpath); err != nil {
			return nil, 0, err
		}
		items = append(items, s)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if getNode, err := fsGetNodeFromBus(app); err == nil {
		for i := range items {
			if info, found, err := getNode(ctx, items[i].DirectoryVNodeID); err == nil && found {
				items[i].DirectoryName = info.Name
				items[i].DirectoryPath = info.SlashPath
			}
		}
	}
	return items, total, nil
}

func getGitSync(ctx context.Context, pool *pgxpool.Pool, app *core.App, directoryID int64) (GitSync, error) {
	var s GitSync
	err := pool.QueryRow(ctx, `
		SELECT directory_vnode_id, created_at, updated_at, git_url, git_identifier, last_synced_commit_hash, subpath
		FROM `+tableGitSyncs+` WHERE directory_vnode_id = $1`, directoryID,
	).Scan(&s.DirectoryVNodeID, &s.CreatedAt, &s.UpdatedAt, &s.GitURL, &s.GitIdentifier, &s.LastSyncedCommitHash, &s.Subpath)
	if errors.Is(err, pgx.ErrNoRows) {
		return GitSync{}, errNotFound
	}
	if err != nil {
		return GitSync{}, err
	}
	if getNode, err := fsGetNodeFromBus(app); err == nil {
		if info, found, err := getNode(ctx, s.DirectoryVNodeID); err == nil && found {
			s.DirectoryName = info.Name
			s.DirectoryPath = info.SlashPath
		}
	}
	return s, nil
}

func gitSyncExists(ctx context.Context, pool *pgxpool.Pool, directoryID int64) bool {
	var one int
	return pool.QueryRow(ctx, `SELECT 1 FROM `+tableGitSyncs+` WHERE directory_vnode_id = $1`, directoryID).Scan(&one) == nil
}

func createGitSync(ctx context.Context, pool *pgxpool.Pool, in syncWrite) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO `+tableGitSyncs+` (directory_vnode_id, git_url, git_identifier, subpath)
		VALUES ($1, $2, $3, $4)`,
		in.DirectoryVNodeID, in.GitURL, in.GitIdentifier, in.Subpath,
	)
	return mapWriteErr(err)
}

func updateGitSync(ctx context.Context, pool *pgxpool.Pool, oldID int64, in syncWrite) error {
	tag, err := pool.Exec(ctx, `
		UPDATE `+tableGitSyncs+`
		SET directory_vnode_id = $1, git_url = $2, git_identifier = $3, subpath = $4, updated_at = now()
		WHERE directory_vnode_id = $5`,
		in.DirectoryVNodeID, in.GitURL, in.GitIdentifier, in.Subpath, oldID,
	)
	if err != nil {
		return mapWriteErr(err)
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	return nil
}

func deleteGitSync(ctx context.Context, pool *pgxpool.Pool, directoryID int64) error {
	tag, err := pool.Exec(ctx, `DELETE FROM `+tableGitSyncs+` WHERE directory_vnode_id = $1`, directoryID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	return nil
}

func recordSyncedCommit(ctx context.Context, pool *pgxpool.Pool, directoryID int64, commitID string) error {
	_, err := pool.Exec(ctx, `
		UPDATE `+tableGitSyncs+`
		SET last_synced_commit_hash = $1, updated_at = now()
		WHERE directory_vnode_id = $2`,
		commitID, directoryID,
	)
	return err
}
