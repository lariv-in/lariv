package lib

import (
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
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	"github.com/lariv-in/lariv/plugins/mdbook/lib/fragments"
)

func routePath(app *core.App, name string) string {
	p, _ := httplib.Path(app, routeOwner, name)
	return p
}

func optionalRoutePath(app *core.App, owner, name string) string {
	p, err := httplib.Path(app, owner, name)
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
			if err == io.EOF || err != nil {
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

func prefsView(app *core.App, r *http.Request, p Preferences, errMsg, notice string) fragments.PrefsView {
	srcDisplay, outDisplay := "", ""
	if getNode, err := fsGetNodeFromBus(app); err == nil {
		if p.SourceVNodeID > 0 {
			if info, ok, err := getNode(r.Context(), p.SourceVNodeID); err == nil && ok {
				srcDisplay = info.SlashPath
			}
		}
		if p.OutputVNodeID > 0 {
			if info, ok, err := getNode(r.Context(), p.OutputVNodeID); err == nil && ok {
				outDisplay = info.SlashPath
			}
		}
	}
	srcID, outID := "", ""
	if p.SourceVNodeID > 0 {
		srcID = strconv.FormatInt(p.SourceVNodeID, 10)
	}
	if p.OutputVNodeID > 0 {
		outID = strconv.FormatInt(p.OutputVNodeID, 10)
	}
	picker := optionalRoutePath(app, "filesystem", "select")
	return fragments.PrefsView{
		Action:        routePath(app, namePrefsGet),
		BuildAction:   routePath(app, nameBuildPost),
		SourceID:      srcID,
		SourceDisplay: srcDisplay,
		OutputID:      outID,
		OutputDisplay: outDisplay,
		PickerHref:    picker,
		URLPrefix:     p.URLPrefix,
		BuildOnServe:  p.BuildOnServe,
		Error:         errMsg,
		Notice:        notice,
	}
}

func handlePrefsGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	prefs, err := loadPreferences(r.Context(), app)
	errMsg := ""
	if err != nil {
		log.Printf("mdbook: load preferences: %v", err)
		errMsg = err.Error()
		prefs = Preferences{URLPrefix: defaultURLPrefix, BuildOnServe: true}
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:  "mdBook Preferences",
		Menu:   fragments.MenuItem{Title: "Preferences", Href: routePath(app, namePrefsGet), Active: true},
		Crumbs: []fragments.Crumb{{Label: "mdBook"}},
		Main:   fragments.PrefsPage(prefsView(app, r, prefs, errMsg, r.URL.Query().Get("notice"))),
	})
}

func handlePrefsPost(app *core.App, w http.ResponseWriter, r *http.Request) {
	vals := requestValues(r)
	srcID, _ := strconv.ParseInt(strings.TrimSpace(vals.Get("source_vnode_id")), 10, 64)
	outID, _ := strconv.ParseInt(strings.TrimSpace(vals.Get("output_vnode_id")), 10, 64)
	rawPrefix := strings.TrimSpace(vals.Get("url_prefix"))
	buildOnServe := vals.Get("build_on_serve") != ""

	p := Preferences{
		ID:            1,
		SourceVNodeID: srcID,
		OutputVNodeID: outID,
		URLPrefix:     rawPrefix,
		BuildOnServe:  buildOnServe,
	}
	var errMsg string
	prefix, err := NormalizePrefix(rawPrefix)
	switch {
	case err != nil:
		errMsg = err.Error()
	case srcID <= 0:
		errMsg = "Source directory is required."
	case outID <= 0:
		errMsg = "Output directory is required."
	default:
		p.URLPrefix = prefix
		if _, err := savePreferences(r.Context(), app, p); err != nil {
			log.Printf("mdbook: save preferences: %v", err)
			errMsg = err.Error()
		}
	}
	if errMsg != "" {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:  "mdBook Preferences",
			Menu:   fragments.MenuItem{Title: "Preferences", Href: routePath(app, namePrefsGet), Active: true},
			Crumbs: []fragments.Crumb{{Label: "mdBook"}},
			Main:   fragments.PrefsPage(prefsView(app, r, p, errMsg, "")),
		})
		return
	}
	http.Redirect(w, r, routePath(app, namePrefsGet)+"?notice=Saved", http.StatusSeeOther)
}

func handleBuildPost(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	prefs, err := loadPreferences(r.Context(), app)
	if err != nil {
		log.Printf("mdbook: load preferences for build: %v", err)
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:  "mdBook Preferences",
			Menu:   fragments.MenuItem{Title: "Preferences", Href: routePath(app, namePrefsGet), Active: true},
			Crumbs: []fragments.Crumb{{Label: "mdBook"}},
			Main:   fragments.PrefsPage(prefsView(app, r, Preferences{URLPrefix: defaultURLPrefix}, err.Error(), "")),
		})
		return
	}
	outcome, err := Publish(r.Context(), app, prefs, actor)
	if err != nil {
		log.Printf("mdbook: build failed: %v", err)
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:  "mdBook Preferences",
			Menu:   fragments.MenuItem{Title: "Preferences", Href: routePath(app, namePrefsGet), Active: true},
			Crumbs: []fragments.Crumb{{Label: "mdBook"}},
			Main:   fragments.PrefsPage(prefsView(app, r, prefs, err.Error(), "")),
		})
		return
	}
	var notice string
	switch outcome.Kind {
	case OutcomeMissingSource:
		notice = "Source directory not found; skipped build."
	case OutcomeMissingSummary:
		notice = fmt.Sprintf("%s is missing %s; skipped build.", outcome.Source, outcome.Relative)
	case OutcomePublished:
		notice = fmt.Sprintf("Published %d files at %s.", outcome.Files, outcome.Prefix)
	}
	http.Redirect(w, r, routePath(app, namePrefsGet)+"?notice="+url.QueryEscape(notice), http.StatusSeeOther)
}
