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
	errNotFound      = errors.New("not found")
	errInvalidSearch = errors.New("invalid search query")
	errConflict      = errors.New("a blog post with that slug already exists")
)

type listQuery struct {
	Query    string
	Sort     string
	Page     int
	PageSize int
}

type postWrite struct {
	Title       string
	Slug        string
	Description *string
	CreatedByID int64
	Content     *string
	TagIDs      []int64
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
		return "id", "DESC"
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

func postOrderField(label string) (string, bool) {
	switch label {
	case "title":
		return "title", true
	case "slug":
		return "slug", true
	case "created_at", "created":
		return "created_at", true
	case "updated_at", "updated":
		return "updated_at", true
	default:
		return "", false
	}
}

func tagOrderField(label string) (string, bool) {
	switch label {
	case "name":
		return "name", true
	case "created_at", "created":
		return "created_at", true
	default:
		return "", false
	}
}

func listPosts(ctx context.Context, pool *pgxpool.Pool, app *core.App, q listQuery) ([]Post, int64, error) {
	m, err := postModel(app)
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
	idField, _ := m.Field("id")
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

	cols := []string{"id", "created_at", "updated_at", "title", "slug", "description", "created_by_id", "content"}
	fields := make([]pgdb.ModelField, len(cols))
	for i, c := range cols {
		f, _ := m.Field(c)
		fields[i] = f
	}
	sortLabel, sortDir := splitSort(q.Sort)
	orderCol := "id"
	if mapped, ok := postOrderField(sortLabel); ok {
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

	var posts []Post
	for rows.Next() {
		var p Post
		if err := rows.Scan(&p.ID, &p.CreatedAt, &p.UpdatedAt, &p.Title, &p.Slug, &p.Description, &p.CreatedByID, &p.Content); err != nil {
			return nil, 0, err
		}
		posts = append(posts, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(posts) > 0 {
		authors, err := lookupAuthorNames(ctx, pool, posts)
		if err == nil {
			for i := range posts {
				posts[i].AuthorName = authors[posts[i].CreatedByID]
			}
		}
		tagsByPost, err := lookupTagsForPosts(ctx, pool, posts)
		if err == nil {
			for i := range posts {
				posts[i].Tags = tagsByPost[posts[i].ID]
			}
		}
	}
	return posts, total, nil
}

func getPost(ctx context.Context, pool *pgxpool.Pool, id int64) (Post, error) {
	var p Post
	err := pool.QueryRow(ctx, `
		SELECT id, created_at, updated_at, title, slug, description, created_by_id, content
		FROM `+tablePosts+` WHERE id = $1`, id,
	).Scan(&p.ID, &p.CreatedAt, &p.UpdatedAt, &p.Title, &p.Slug, &p.Description, &p.CreatedByID, &p.Content)
	if errors.Is(err, pgx.ErrNoRows) {
		return Post{}, errNotFound
	}
	if err != nil {
		return Post{}, err
	}
	if name, err := lookupAuthorName(ctx, pool, p.CreatedByID); err == nil {
		p.AuthorName = name
	}
	if tags, err := lookupTagsForPost(ctx, pool, p.ID); err == nil {
		p.Tags = tags
	}
	return p, nil
}

func createPost(ctx context.Context, pool *pgxpool.Pool, in postWrite) (int64, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO `+tablePosts+` (title, slug, description, created_by_id, content)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id`,
		in.Title, in.Slug, in.Description, in.CreatedByID, in.Content,
	).Scan(&id)
	if err != nil {
		return 0, mapWriteErr(err)
	}
	if err := replacePostTags(ctx, tx, id, in.TagIDs); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return id, nil
}

func updatePost(ctx context.Context, pool *pgxpool.Pool, id int64, in postWrite) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `
		UPDATE `+tablePosts+`
		SET title = $1, slug = $2, description = $3, created_by_id = $4, content = $5, updated_at = now()
		WHERE id = $6`,
		in.Title, in.Slug, in.Description, in.CreatedByID, in.Content, id,
	)
	if err != nil {
		return mapWriteErr(err)
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	if err := replacePostTags(ctx, tx, id, in.TagIDs); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func deletePost(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tag, err := pool.Exec(ctx, `DELETE FROM `+tablePosts+` WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	return nil
}

func replacePostTags(ctx context.Context, tx pgx.Tx, postID int64, tagIDs []int64) error {
	if _, err := tx.Exec(ctx, `DELETE FROM `+tableTagLink+` WHERE blog_id = $1`, postID); err != nil {
		return err
	}
	seen := make(map[int64]struct{}, len(tagIDs))
	for _, tid := range tagIDs {
		if tid <= 0 {
			continue
		}
		if _, dup := seen[tid]; dup {
			continue
		}
		seen[tid] = struct{}{}
		if _, err := tx.Exec(ctx, `INSERT INTO `+tableTagLink+` (blog_id, blog_tag_id) VALUES ($1, $2)`, postID, tid); err != nil {
			return err
		}
	}
	return nil
}

func listTags(ctx context.Context, pool *pgxpool.Pool, app *core.App, q listQuery) ([]Tag, int64, error) {
	m, err := tagModel(app)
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
	idField, _ := m.Field("id")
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

	cols := []string{"id", "created_at", "updated_at", "name"}
	fields := make([]pgdb.ModelField, len(cols))
	for i, c := range cols {
		f, _ := m.Field(c)
		fields[i] = f
	}
	sortLabel, sortDir := splitSort(q.Sort)
	orderCol := "id"
	if mapped, ok := tagOrderField(sortLabel); ok {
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

	var tags []Tag
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt, &t.Name); err != nil {
			return nil, 0, err
		}
		tags = append(tags, t)
	}
	return tags, total, rows.Err()
}

func getTag(ctx context.Context, pool *pgxpool.Pool, id int64) (Tag, error) {
	var t Tag
	err := pool.QueryRow(ctx, `SELECT id, created_at, updated_at, name FROM `+tableTags+` WHERE id = $1`, id).
		Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt, &t.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return Tag{}, errNotFound
	}
	return t, err
}

func createTag(ctx context.Context, pool *pgxpool.Pool, name string) (int64, error) {
	var id int64
	err := pool.QueryRow(ctx, `INSERT INTO `+tableTags+` (name) VALUES ($1) RETURNING id`, name).Scan(&id)
	return id, err
}

func updateTag(ctx context.Context, pool *pgxpool.Pool, id int64, name string) error {
	tag, err := pool.Exec(ctx, `UPDATE `+tableTags+` SET name = $1, updated_at = now() WHERE id = $2`, name, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	return nil
}

func deleteTag(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tag, err := pool.Exec(ctx, `DELETE FROM `+tableTags+` WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	return nil
}

func lookupAuthorName(ctx context.Context, pool *pgxpool.Pool, userID int64) (string, error) {
	var name string
	err := pool.QueryRow(ctx, `SELECT COALESCE(NULLIF(name, ''), email, '') FROM users.users WHERE id = $1`, userID).Scan(&name)
	return name, err
}

func lookupAuthorNames(ctx context.Context, pool *pgxpool.Pool, posts []Post) (map[int64]string, error) {
	ids := make([]int64, 0, len(posts))
	seen := make(map[int64]struct{}, len(posts))
	for _, p := range posts {
		if _, ok := seen[p.CreatedByID]; !ok {
			seen[p.CreatedByID] = struct{}{}
			ids = append(ids, p.CreatedByID)
		}
	}
	rows, err := pool.Query(ctx, `SELECT id, COALESCE(NULLIF(name, ''), email, '') FROM users.users WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]string, len(ids))
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

func lookupTagsForPost(ctx context.Context, pool *pgxpool.Pool, postID int64) ([]Tag, error) {
	rows, err := pool.Query(ctx, `
		SELECT t.id, t.created_at, t.updated_at, t.name
		FROM `+tableTags+` t
		JOIN `+tableTagLink+` l ON l.blog_tag_id = t.id
		WHERE l.blog_id = $1
		ORDER BY t.name ASC, t.id ASC`, postID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tags []Tag
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt, &t.Name); err != nil {
			return nil, err
		}
		tags = append(tags, t)
	}
	return tags, rows.Err()
}

func lookupTagsForPosts(ctx context.Context, pool *pgxpool.Pool, posts []Post) (map[int64][]Tag, error) {
	ids := make([]int64, len(posts))
	for i, p := range posts {
		ids[i] = p.ID
	}
	rows, err := pool.Query(ctx, `
		SELECT l.blog_id, t.id, t.created_at, t.updated_at, t.name
		FROM `+tableTagLink+` l
		JOIN `+tableTags+` t ON t.id = l.blog_tag_id
		WHERE l.blog_id = ANY($1)
		ORDER BY t.name ASC, t.id ASC`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64][]Tag, len(posts))
	for rows.Next() {
		var postID int64
		var t Tag
		if err := rows.Scan(&postID, &t.ID, &t.CreatedAt, &t.UpdatedAt, &t.Name); err != nil {
			return nil, err
		}
		out[postID] = append(out[postID], t)
	}
	return out, rows.Err()
}

func loadTagsByIDs(ctx context.Context, pool *pgxpool.Pool, ids []int64) ([]Tag, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `SELECT id, created_at, updated_at, name FROM `+tableTags+` WHERE id = ANY($1) ORDER BY name ASC, id ASC`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tags []Tag
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt, &t.Name); err != nil {
			return nil, err
		}
		tags = append(tags, t)
	}
	return tags, rows.Err()
}
