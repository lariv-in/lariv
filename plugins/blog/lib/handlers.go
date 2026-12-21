package lib

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/blog/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	larivmarkdown "github.com/lariv-in/lariv/plugins/lariv_markdown/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var postColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "title", Label: "Title", Default: true},
	{Key: "slug", Label: "Slug", Default: true},
	{Key: "author", Label: "Author", Default: true},
	{Key: "tags", Label: "Tags", Default: true},
	{Key: "description", Label: "Description", Default: false},
	{Key: "created_at", Label: "Created", Default: true},
	{Key: "updated_at", Label: "Updated", Default: false},
}

var tagColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "name", Label: "Name", Default: true},
	{Key: "created_at", Label: "Created", Default: true},
	{Key: "updated_at", Label: "Updated", Default: false},
}

func routePath(app *core.App, name string, args ...string) string {
	p, _ := httplib.Path(app, routeOwner, name, args...)
	return p
}

func optionalRoutePath(app *core.App, owner, name string, args ...string) string {
	p, err := httplib.Path(app, owner, name, args...)
	if err != nil {
		return ""
	}
	return p
}

func requestValues(r *http.Request) url.Values {
	out := url.Values{}
	for k, vs := range r.URL.Query() {
		out[k] = append([]string(nil), vs...)
	}
	if r.Method == http.MethodGet || r.Body == nil {
		return out
	}
	ct, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/") {
		mr := multipart.NewReader(r.Body, params["boundary"])
		for {
			part, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				break
			}
			name := part.FormName()
			if name == "" {
				continue
			}
			b, err := io.ReadAll(io.LimitReader(part, 8<<20))
			if err != nil {
				continue
			}
			out.Add(name, string(b))
		}
		return out
	}
	if err := r.ParseForm(); err == nil {
		for k, vs := range r.PostForm {
			out[k] = append([]string(nil), vs...)
		}
	}
	return out
}

func parsePage(raw string) int {
	p, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || p < 1 {
		return 1
	}
	return p
}

func parseID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	return id, err == nil && id > 0
}

func pageURL(base string, q listQuery, columns string, extra url.Values) string {
	v := url.Values{}
	if q.Query != "" {
		v.Set("q", q.Query)
	}
	if q.Sort != "" {
		v.Set("sort", q.Sort)
	}
	if q.Page > 1 {
		v.Set("page", strconv.Itoa(q.Page))
	}
	if q.PageSize > 0 {
		v.Set("page_size", strconv.Itoa(q.PageSize))
	}
	if columns != "" {
		v.Set("columns", columns)
	}
	for k, vs := range extra {
		for _, val := range vs {
			v.Add(k, val)
		}
	}
	if enc := v.Encode(); enc != "" {
		return base + "?" + enc
	}
	return base
}

func toggleSort(current, field string) string {
	label, dir := splitSort(current)
	if label == field && dir == "ASC" {
		return field + " DESC"
	}
	return field + " ASC"
}

func moduleMenu(app *core.App, active string) fragments.MenuSection {
	return fragments.MenuSection{
		Title: "Blog",
		Items: []fragments.MenuItem{
			{Title: "Posts", Href: routePath(app, namePostsList), Active: active == "posts"},
			{Title: "Tags", Href: routePath(app, nameTagsList), Active: active == "tags"},
		},
	}
}

func handlePostsList(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	vals := requestValues(r)
	q := listQuery{
		Query:    strings.TrimSpace(vals.Get("q")),
		Sort:     strings.TrimSpace(vals.Get("sort")),
		Page:     parsePage(vals.Get("page")),
		PageSize: webcomponents.ParsePageSize(vals.Get("page_size")),
	}
	colOpts, enabled, colEncoded := webcomponents.ParseColumns(strings.TrimSpace(vals.Get("columns")), postColumnSpecs)
	colRaw := colEncoded
	listErr := ""
	posts, total, err := listPosts(r.Context(), pool, app, q)
	if errors.Is(err, errInvalidSearch) {
		listErr = err.Error()
		posts, total = nil, 0
	} else if err != nil {
		serverError(w, err)
		return
	}
	pages := max(1, int((total+int64(q.PageSize)-1)/int64(q.PageSize)))
	base := routePath(app, namePostsList)
	rows := make([]fragments.PostRow, 0, len(posts))
	for _, p := range posts {
		idStr := strconv.FormatInt(p.ID, 10)
		tagNames := make([]string, len(p.Tags))
		for i, t := range p.Tags {
			tagNames[i] = t.Name
		}
		desc := ""
		if p.Description != nil {
			desc = *p.Description
		}
		rows = append(rows, fragments.PostRow{
			ID:          idStr,
			Title:       p.Title,
			Slug:        p.Slug,
			Author:      p.AuthorName,
			Tags:        strings.Join(tagNames, ", "),
			Description: desc,
			CreatedAt:   p.CreatedAt.Format("2006-01-02 15:04"),
			UpdatedAt:   p.UpdatedAt.Format("2006-01-02 15:04"),
			Href:        routePath(app, namePostDetail, idStr),
			EditHref:    routePath(app, namePostEdit, idStr),
			DeleteHref:  routePath(app, namePostDelete, idStr),
		})
	}
	view := fragments.PostListView{
		Action:     base,
		Query:      q.Query,
		Sort:       q.Sort,
		Page:       q.Page,
		Pages:      pages,
		PageSize:   q.PageSize,
		Error:      listErr,
		Schema:     luceneSchemaJSON(app, true),
		Columns:    colOpts,
		Enabled:    enabled,
		Rows:       rows,
		CreateHref: routePath(app, namePostCreate),
		TitleHref:  pageURL(base, listQuery{Query: q.Query, Sort: toggleSort(q.Sort, "title"), Page: 1, PageSize: q.PageSize}, colRaw, nil),
		SlugHref:   pageURL(base, listQuery{Query: q.Query, Sort: toggleSort(q.Sort, "slug"), Page: 1, PageSize: q.PageSize}, colRaw, nil),
		DateHref:   pageURL(base, listQuery{Query: q.Query, Sort: toggleSort(q.Sort, "created_at"), Page: 1, PageSize: q.PageSize}, colRaw, nil),
		PrevHref:   pageURL(base, listQuery{Query: q.Query, Sort: q.Sort, Page: max(1, q.Page-1), PageSize: q.PageSize}, colRaw, nil),
		NextHref:   pageURL(base, listQuery{Query: q.Query, Sort: q.Sort, Page: min(pages, q.Page+1), PageSize: q.PageSize}, colRaw, nil),
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:  "Blog Posts",
		Menus:  []fragments.MenuSection{moduleMenu(app, "posts")},
		Crumbs: []fragments.Crumb{{Label: "Blog"}},
		Main:   fragments.PostListPage(view),
	})
}

func luceneSchemaJSON(app *core.App, isPost bool) string {
	var m interface{ LuceneSchema() (string, error) }
	var err error
	if isPost {
		m, err = postModel(app)
	} else {
		m, err = tagModel(app)
	}
	if err != nil || m == nil {
		return "{}"
	}
	s, err := m.LuceneSchema()
	if err != nil {
		return "{}"
	}
	return s
}

func postFormView(app *core.App, action, title, submit, errMsg string, p Post, tagIDs []int64, tagItems []fragments.TagOption) fragments.PostFormView {
	desc, content := "", ""
	if p.Description != nil {
		desc = *p.Description
	}
	if p.Content != nil {
		content = *p.Content
	}
	tagsJSON, _ := json.Marshal(tagItems)
	authorID := ""
	if p.CreatedByID > 0 {
		authorID = strconv.FormatInt(p.CreatedByID, 10)
	}
	deleteHref := ""
	if p.ID > 0 {
		deleteHref = routePath(app, namePostDelete, strconv.FormatInt(p.ID, 10))
	}
	return fragments.PostFormView{
		Action:         action,
		Title:          title,
		Submit:         submit,
		Error:          errMsg,
		PostTitle:      p.Title,
		Slug:           p.Slug,
		Description:    desc,
		AuthorID:       authorID,
		AuthorDisplay:  p.AuthorName,
		AuthorHref:     optionalRoutePath(app, "users", "select"),
		TagsJSON:       string(tagsJSON),
		TagsHref:       routePath(app, nameTagsSelect) + "?multi=1",
		TagsCreateHref: routePath(app, nameTagCreate),
		Content:        content,
		DeleteHref:     deleteHref,
	}
}

func parseTagIDs(vals url.Values) []int64 {
	var ids []int64
	for _, raw := range vals["tags"] {
		for _, part := range strings.Split(raw, ",") {
			id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
			if err == nil && id > 0 {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

func tagOptions(tags []Tag) []fragments.TagOption {
	out := make([]fragments.TagOption, 0, len(tags))
	for _, t := range tags {
		out = append(out, fragments.TagOption{
			Value:   strconv.FormatInt(t.ID, 10),
			Display: t.Name,
		})
	}
	return out
}

func handlePostCreateGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	var authorName string
	if pool, err := dbPool(app); err == nil && actor.UserID > 0 {
		authorName, _ = lookupAuthorName(r.Context(), pool, actor.UserID)
	}
	p := Post{CreatedByID: actor.UserID, AuthorName: authorName}
	fv := postFormView(app, routePath(app, namePostCreate), "New post", "Create post", "", p, nil, nil)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:  "New Blog Post",
		Modal:  true,
		Menus:  []fragments.MenuSection{moduleMenu(app, "posts")},
		Crumbs: []fragments.Crumb{{Label: "Blog", Href: routePath(app, namePostsList)}, {Label: "New post"}},
		Main:   fragments.PostForm(fv),
	})
}

func handlePostCreatePost(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	vals := requestValues(r)
	actor, _ := actorFromBus(app, r.Context())
	title := strings.TrimSpace(vals.Get("title"))
	slug := ResolveBlogSlug(title, vals.Get("slug"))
	desc := strings.TrimSpace(vals.Get("description"))
	content := vals.Get("content")
	authorID, _ := strconv.ParseInt(strings.TrimSpace(vals.Get("created_by_id")), 10, 64)
	if authorID <= 0 {
		authorID = actor.UserID
	}
	tagIDs := parseTagIDs(vals)

	p := Post{Title: title, Slug: slug, CreatedByID: authorID}
	if desc != "" {
		p.Description = &desc
	}
	if content != "" {
		p.Content = &content
	}
	if authorID > 0 {
		p.AuthorName, _ = lookupAuthorName(r.Context(), pool, authorID)
	}
	loadedTags, _ := loadTagsByIDs(r.Context(), pool, tagIDs)

	var errMsg string
	if title == "" {
		errMsg = "Title is required."
	} else if authorID <= 0 {
		errMsg = "Author is required."
	}
	if errMsg == "" {
		id, err := createPost(r.Context(), pool, postWrite{
			Title:       title,
			Slug:        slug,
			Description: p.Description,
			CreatedByID: authorID,
			Content:     p.Content,
			TagIDs:      tagIDs,
		})
		if err == nil {
			http.Redirect(w, r, routePath(app, namePostDetail, strconv.FormatInt(id, 10)), http.StatusSeeOther)
			return
		}
		if errors.Is(err, errConflict) {
			errMsg = err.Error()
		} else {
			log.Printf("blog: create post: %v", err)
			errMsg = err.Error()
		}
	}
	fv := postFormView(app, routePath(app, namePostCreate), "New post", "Create post", errMsg, p, tagIDs, tagOptions(loadedTags))
	renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
		Title:  "New Blog Post",
		Menus:  []fragments.MenuSection{moduleMenu(app, "posts")},
		Crumbs: []fragments.Crumb{{Label: "Blog", Href: routePath(app, namePostsList)}, {Label: "New post"}},
		Main:   fragments.PostForm(fv),
	})
}

func handlePostDetail(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	p, err := getPost(r.Context(), pool, id)
	if errors.Is(err, errNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	idStr := strconv.FormatInt(p.ID, 10)
	desc, rawContent, renderedHTML := "", "", ""
	if p.Description != nil {
		desc = *p.Description
	}
	if p.Content != nil {
		rawContent = *p.Content
		renderedHTML = larivmarkdown.RenderSafe(rawContent)
	}
	tags := make([]fragments.TagLink, len(p.Tags))
	for i, t := range p.Tags {
		tags[i] = fragments.TagLink{
			Name: t.Name,
			Href: routePath(app, nameTagDetail, strconv.FormatInt(t.ID, 10)),
		}
	}
	authorHref := optionalRoutePath(app, "users", "user", strconv.FormatInt(p.CreatedByID, 10))
	view := fragments.PostDetailView{
		Title:       p.Title,
		Slug:        p.Slug,
		Description: desc,
		AuthorName:  p.AuthorName,
		AuthorHref:  authorHref,
		Tags:        tags,
		ContentRaw:  rawContent,
		ContentHTML: renderedHTML,
		CreatedAt:   p.CreatedAt.Format("2006-01-02 15:04"),
		UpdatedAt:   p.UpdatedAt.Format("2006-01-02 15:04"),
		EditHref:    routePath(app, namePostEdit, idStr),
		DeleteHref:  routePath(app, namePostDelete, idStr),
		PublicHref:  "/blogs/" + p.Slug,
	}
	itemMenu := fragments.MenuSection{
		Title: p.Title,
		Items: []fragments.MenuItem{
			{Title: "Detail", Href: routePath(app, namePostDetail, idStr), Active: true},
		},
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:  p.Title,
		Menus:  []fragments.MenuSection{itemMenu, moduleMenu(app, "posts")},
		Crumbs: []fragments.Crumb{{Label: "Blog", Href: routePath(app, namePostsList)}, {Label: p.Title}},
		Main:   fragments.PostDetailPage(view),
	})
}

func handlePostEditGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	p, err := getPost(r.Context(), pool, id)
	if errors.Is(err, errNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	idStr := strconv.FormatInt(p.ID, 10)
	tagIDs := make([]int64, len(p.Tags))
	for i, t := range p.Tags {
		tagIDs[i] = t.ID
	}
	fv := postFormView(app, routePath(app, namePostEdit, idStr), "Edit post", "Save changes", "", p, tagIDs, tagOptions(p.Tags))
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:  "Edit " + p.Title,
		Modal:  true,
		Menus:  []fragments.MenuSection{moduleMenu(app, "posts")},
		Crumbs: []fragments.Crumb{{Label: "Blog", Href: routePath(app, namePostsList)}, {Label: p.Title, Href: routePath(app, namePostDetail, idStr)}, {Label: "Edit"}},
		Main:   fragments.PostForm(fv),
	})
}

func handlePostEditPost(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	existing, err := getPost(r.Context(), pool, id)
	if errors.Is(err, errNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	vals := requestValues(r)
	title := strings.TrimSpace(vals.Get("title"))
	slug := ResolveBlogSlug(title, vals.Get("slug"))
	desc := strings.TrimSpace(vals.Get("description"))
	content := vals.Get("content")
	authorID, _ := strconv.ParseInt(strings.TrimSpace(vals.Get("created_by_id")), 10, 64)
	if authorID <= 0 {
		authorID = existing.CreatedByID
	}
	tagIDs := parseTagIDs(vals)

	p := Post{ID: id, Title: title, Slug: slug, CreatedByID: authorID}
	if desc != "" {
		p.Description = &desc
	}
	if content != "" {
		p.Content = &content
	}
	if authorID > 0 {
		p.AuthorName, _ = lookupAuthorName(r.Context(), pool, authorID)
	}
	loadedTags, _ := loadTagsByIDs(r.Context(), pool, tagIDs)

	var errMsg string
	if title == "" {
		errMsg = "Title is required."
	}
	if errMsg == "" {
		err := updatePost(r.Context(), pool, id, postWrite{
			Title:       title,
			Slug:        slug,
			Description: p.Description,
			CreatedByID: authorID,
			Content:     p.Content,
			TagIDs:      tagIDs,
		})
		if err == nil {
			http.Redirect(w, r, routePath(app, namePostDetail, strconv.FormatInt(id, 10)), http.StatusSeeOther)
			return
		}
		if !errors.Is(err, errConflict) {
			log.Printf("blog: update post %d: %v", id, err)
		}
		errMsg = err.Error()
	}
	idStr := strconv.FormatInt(id, 10)
	fv := postFormView(app, routePath(app, namePostEdit, idStr), "Edit post", "Save changes", errMsg, p, tagIDs, tagOptions(loadedTags))
	renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
		Title:  "Edit " + title,
		Menus:  []fragments.MenuSection{moduleMenu(app, "posts")},
		Crumbs: []fragments.Crumb{{Label: "Blog", Href: routePath(app, namePostsList)}, {Label: title, Href: routePath(app, namePostDetail, idStr)}, {Label: "Edit"}},
		Main:   fragments.PostForm(fv),
	})
}

func handlePostDeleteGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	p, err := getPost(r.Context(), pool, id)
	if errors.Is(err, errNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	idStr := strconv.FormatInt(id, 10)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:  "Delete " + p.Title,
		Modal:  true,
		Menus:  []fragments.MenuSection{moduleMenu(app, "posts")},
		Crumbs: []fragments.Crumb{{Label: "Blog", Href: routePath(app, namePostsList)}, {Label: p.Title, Href: routePath(app, namePostDetail, idStr)}, {Label: "Delete"}},
		Main: fragments.ConfirmDelete(fragments.ConfirmView{
			Action:  routePath(app, namePostDelete, idStr),
			Title:   "Delete post",
			Message: fmt.Sprintf("Permanently delete %q?", p.Title),
			Submit:  "Delete post",
		}),
	})
}

func handlePostDeletePost(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if err := deletePost(r.Context(), pool, id); err != nil && !errors.Is(err, errNotFound) {
		log.Printf("blog: delete post %d: %v", id, err)
		idStr := strconv.FormatInt(id, 10)
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Delete post",
			Main: fragments.ConfirmDelete(fragments.ConfirmView{
				Action: routePath(app, namePostDelete, idStr),
				Title:  "Delete post",
				Error:  err.Error(),
				Submit: "Delete post",
			}),
		})
		return
	}
	http.Redirect(w, r, routePath(app, namePostsList), http.StatusSeeOther)
}

func handleTagsList(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderTagsTable(app, w, r, false)
}

func handleTagsSelect(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderTagsTable(app, w, r, true)
}

func renderTagsTable(app *core.App, w http.ResponseWriter, r *http.Request, picker bool) {
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	vals := requestValues(r)
	q := listQuery{
		Query:    strings.TrimSpace(vals.Get("q")),
		Sort:     strings.TrimSpace(vals.Get("sort")),
		Page:     parsePage(vals.Get("page")),
		PageSize: webcomponents.ParsePageSize(vals.Get("page_size")),
	}
	colOpts, enabled, colEncoded := webcomponents.ParseColumns(strings.TrimSpace(vals.Get("columns")), tagColumnSpecs)
	colRaw := colEncoded
	listErr := ""
	tags, total, err := listTags(r.Context(), pool, app, q)
	if errors.Is(err, errInvalidSearch) {
		listErr = err.Error()
		tags, total = nil, 0
	} else if err != nil {
		serverError(w, err)
		return
	}
	pages := max(1, int((total+int64(q.PageSize)-1)/int64(q.PageSize)))
	base := routePath(app, nameTagsList)
	extra := url.Values{}
	forID := strings.TrimSpace(vals.Get("for"))
	multi := vals.Get("multi") == "1"
	if picker {
		base = routePath(app, nameTagsSelect)
		if forID != "" {
			extra.Set("for", forID)
		}
		if multi {
			extra.Set("multi", "1")
		}
	}
	rows := make([]fragments.TagRow, 0, len(tags))
	for _, t := range tags {
		idStr := strconv.FormatInt(t.ID, 10)
		rows = append(rows, fragments.TagRow{
			ID:         idStr,
			Name:       t.Name,
			CreatedAt:  t.CreatedAt.Format("2006-01-02 15:04"),
			UpdatedAt:  t.UpdatedAt.Format("2006-01-02 15:04"),
			Href:       routePath(app, nameTagDetail, idStr),
			EditHref:   routePath(app, nameTagEdit, idStr),
			DeleteHref: routePath(app, nameTagDelete, idStr),
		})
	}
	view := fragments.TagListView{
		Action:     base,
		Query:      q.Query,
		Sort:       q.Sort,
		Page:       q.Page,
		Pages:      pages,
		PageSize:   q.PageSize,
		Error:      listErr,
		Schema:     luceneSchemaJSON(app, false),
		Columns:    colOpts,
		Enabled:    enabled,
		Rows:       rows,
		CreateHref: routePath(app, nameTagCreate),
		NameHref:   pageURL(base, listQuery{Query: q.Query, Sort: toggleSort(q.Sort, "name"), Page: 1, PageSize: q.PageSize}, colRaw, extra),
		DateHref:   pageURL(base, listQuery{Query: q.Query, Sort: toggleSort(q.Sort, "created_at"), Page: 1, PageSize: q.PageSize}, colRaw, extra),
		PrevHref:   pageURL(base, listQuery{Query: q.Query, Sort: q.Sort, Page: max(1, q.Page-1), PageSize: q.PageSize}, colRaw, extra),
		NextHref:   pageURL(base, listQuery{Query: q.Query, Sort: q.Sort, Page: min(pages, q.Page+1), PageSize: q.PageSize}, colRaw, extra),
		ForID:      forID,
		Multi:      multi,
	}
	if picker {
		renderPage(app, w, r, http.StatusOK, fragments.Page{
			Title: "Select Blog Tags",
			Modal: true,
			Main:  fragments.TagPickerPage(view),
		})
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:  "Blog Tags",
		Menus:  []fragments.MenuSection{moduleMenu(app, "tags")},
		Crumbs: []fragments.Crumb{{Label: "Blog", Href: routePath(app, namePostsList)}, {Label: "Tags"}},
		Main:   fragments.TagListPage(view),
	})
}

func handleTagCreateGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	action := webcomponents.WithFor(routePath(app, nameTagCreate), r)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:  "New Tag",
		Modal:  true,
		Menus:  []fragments.MenuSection{moduleMenu(app, "tags")},
		Crumbs: []fragments.Crumb{{Label: "Blog", Href: routePath(app, namePostsList)}, {Label: "Tags", Href: routePath(app, nameTagsList)}, {Label: "New tag"}},
		Main: fragments.TagForm(fragments.TagFormView{
			Action: action,
			Title:  "New tag",
			Submit: "Create tag",
		}),
	})
}

func handleTagCreatePost(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	vals := requestValues(r)
	name := strings.TrimSpace(vals.Get("name"))
	action := webcomponents.WithFor(routePath(app, nameTagCreate), r)
	if name == "" {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "New Tag",
			Menus: []fragments.MenuSection{moduleMenu(app, "tags")},
			Main: fragments.TagForm(fragments.TagFormView{
				Action: action,
				Title:  "New tag",
				Submit: "Create tag",
				Error:  "Name is required.",
			}),
		})
		return
	}
	id, err := createTag(r.Context(), pool, name)
	if err != nil {
		log.Printf("blog: create tag: %v", err)
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "New Tag",
			Menus: []fragments.MenuSection{moduleMenu(app, "tags")},
			Main: fragments.TagForm(fragments.TagFormView{
				Action: action,
				Title:  "New tag",
				Submit: "Create tag",
				Name:   name,
				Error:  err.Error(),
			}),
		})
		return
	}
	http.Redirect(w, r, routePath(app, nameTagDetail, strconv.FormatInt(id, 10)), http.StatusSeeOther)
}

func handleTagDetail(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	t, err := getTag(r.Context(), pool, id)
	if errors.Is(err, errNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	idStr := strconv.FormatInt(id, 10)
	itemMenu := fragments.MenuSection{
		Title: t.Name,
		Items: []fragments.MenuItem{
			{Title: "Detail", Href: routePath(app, nameTagDetail, idStr), Active: true},
		},
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:  t.Name,
		Menus:  []fragments.MenuSection{itemMenu, moduleMenu(app, "tags")},
		Crumbs: []fragments.Crumb{{Label: "Blog", Href: routePath(app, namePostsList)}, {Label: "Tags", Href: routePath(app, nameTagsList)}, {Label: t.Name}},
		Main: fragments.TagDetailPage(fragments.TagDetailView{
			Name:       t.Name,
			CreatedAt:  t.CreatedAt.Format("2006-01-02 15:04"),
			UpdatedAt:  t.UpdatedAt.Format("2006-01-02 15:04"),
			EditHref:   routePath(app, nameTagEdit, idStr),
			DeleteHref: routePath(app, nameTagDelete, idStr),
		}),
	})
}

func handleTagEditGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	t, err := getTag(r.Context(), pool, id)
	if errors.Is(err, errNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	idStr := strconv.FormatInt(id, 10)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:  "Edit " + t.Name,
		Modal:  true,
		Menus:  []fragments.MenuSection{moduleMenu(app, "tags")},
		Crumbs: []fragments.Crumb{{Label: "Blog", Href: routePath(app, namePostsList)}, {Label: "Tags", Href: routePath(app, nameTagsList)}, {Label: t.Name, Href: routePath(app, nameTagDetail, idStr)}, {Label: "Edit"}},
		Main: fragments.TagForm(fragments.TagFormView{
			Action:     routePath(app, nameTagEdit, idStr),
			Title:      "Edit tag",
			Name:       t.Name,
			Submit:     "Save changes",
			DeleteHref: routePath(app, nameTagDelete, idStr),
		}),
	})
}

func handleTagEditPost(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	vals := requestValues(r)
	name := strings.TrimSpace(vals.Get("name"))
	idStr := strconv.FormatInt(id, 10)
	if name == "" {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Edit Tag",
			Menus: []fragments.MenuSection{moduleMenu(app, "tags")},
			Main: fragments.TagForm(fragments.TagFormView{
				Action:     routePath(app, nameTagEdit, idStr),
				Title:      "Edit tag",
				Submit:     "Save changes",
				Error:      "Name is required.",
				DeleteHref: routePath(app, nameTagDelete, idStr),
			}),
		})
		return
	}
	if err := updateTag(r.Context(), pool, id, name); err != nil {
		if errors.Is(err, errNotFound) {
			http.NotFound(w, r)
			return
		}
		log.Printf("blog: update tag %d: %v", id, err)
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Edit Tag",
			Menus: []fragments.MenuSection{moduleMenu(app, "tags")},
			Main: fragments.TagForm(fragments.TagFormView{
				Action:     routePath(app, nameTagEdit, idStr),
				Title:      "Edit tag",
				Name:       name,
				Submit:     "Save changes",
				Error:      err.Error(),
				DeleteHref: routePath(app, nameTagDelete, idStr),
			}),
		})
		return
	}
	http.Redirect(w, r, routePath(app, nameTagDetail, idStr), http.StatusSeeOther)
}

func handleTagDeleteGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	t, err := getTag(r.Context(), pool, id)
	if errors.Is(err, errNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	idStr := strconv.FormatInt(id, 10)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:  "Delete " + t.Name,
		Modal:  true,
		Menus:  []fragments.MenuSection{moduleMenu(app, "tags")},
		Crumbs: []fragments.Crumb{{Label: "Blog", Href: routePath(app, namePostsList)}, {Label: "Tags", Href: routePath(app, nameTagsList)}, {Label: t.Name, Href: routePath(app, nameTagDetail, idStr)}, {Label: "Delete"}},
		Main: fragments.ConfirmDelete(fragments.ConfirmView{
			Action:  routePath(app, nameTagDelete, idStr),
			Title:   "Delete tag",
			Message: fmt.Sprintf("Permanently delete tag %q?", t.Name),
			Submit:  "Delete tag",
		}),
	})
}

func handleTagDeletePost(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if err := deleteTag(r.Context(), pool, id); err != nil && !errors.Is(err, errNotFound) {
		log.Printf("blog: delete tag %d: %v", id, err)
		idStr := strconv.FormatInt(id, 10)
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Delete tag",
			Main: fragments.ConfirmDelete(fragments.ConfirmView{
				Action: routePath(app, nameTagDelete, idStr),
				Title:  "Delete tag",
				Error:  err.Error(),
				Submit: "Delete tag",
			}),
		})
		return
	}
	http.Redirect(w, r, routePath(app, nameTagsList), http.StatusSeeOther)
}
