package lib

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
	"github.com/spf13/cobra"
)

// FragLoginQueryHead is the HTML fragment name registered by lariv.demo_common
// as a head node so clicks on login links from other pages preserve URL query
// parameters.
const FragLoginQueryHead = "lariv.demo_common.login_query_head"

const loginQueryHeadNodeKey = "demo_common.login_query"

const loginQueryHeadJS = `(()=>{if(globalThis.__LARIV_DEMO_COMMON_LOGIN_QUERY__)return;globalThis.__LARIV_DEMO_COMMON_LOGIN_QUERY__=true;const loginPath=__LOGIN_PATH__;if(!loginPath)return;const merge=(target,search)=>{if(!search||search==="?")return target;let u;try{u=new URL(target,window.location.href);}catch{return target;}if(u.origin!==window.location.origin||u.pathname!==loginPath)return target;const existing=new Set(u.searchParams.keys());const incoming=new URLSearchParams(search);let changed=false;for(const [k,v] of incoming.entries()){if(!existing.has(k)){u.searchParams.append(k,v);changed=true;}}return changed?u.toString():target;};document.addEventListener("click",(e)=>{if(window.location.pathname===loginPath||!window.location.search)return;let anchor=null;for(const el of e.composedPath()){if(el instanceof HTMLAnchorElement&&el.hasAttribute("href")){anchor=el;break;}}if(!anchor)return;const next=merge(anchor.href,window.location.search);if(next!==anchor.href)anchor.href=next;},true);})();`

func installLoginQueryHead(app *core.App) error {
	if err := httplib.Register(app, FragLoginQueryHead, httplib.HTMLFragFunc(renderLoginQueryHead)); err != nil {
		return err
	}
	return webcomponents.AddHeadNode(app, webcomponents.HeadNode{
		Key:      loginQueryHeadNodeKey,
		Order:    20,
		Fragment: FragLoginQueryHead,
	})
}

// renderLoginQueryHead emits an inline script that preserves URL query
// parameters when navigating from any non-login page to the login page via a
// link click. It resolves the login route at render time so route relocations
// are respected, and propagates templ.GetNonce(ctx) when CSP nonces are active.
func renderLoginQueryHead(app *core.App, ctx context.Context) templ.Component {
	loginPath, err := httplib.Path(app, "users", "login")
	if err != nil || loginPath == "" {
		return nil
	}
	encoded, err := json.Marshal(loginPath)
	if err != nil {
		return nil
	}
	js := strings.ReplaceAll(loginQueryHeadJS, "__LOGIN_PATH__", string(encoded))
	return inlineScript(ctx, js)
}

// installServeRouteWrapper wraps the "serve" cobra command's RunE (when
// registered) so WrapRoutesForLoginRedirect runs right before the HTTP server
// builds its ServeMux—after every plugin's Register phase and route relocation.
func installServeRouteWrapper(app *core.App) {
	cmds, ok := app.GetItem[*map[string]*cobra.Command]("commands")
	if !ok || cmds == nil {
		return
	}
	serveCmd := (*cmds)["serve"]
	if serveCmd == nil || serveCmd.RunE == nil {
		return
	}
	prev := serveCmd.RunE
	serveCmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := WrapRoutesForLoginRedirect(app); err != nil {
			return err
		}
		return prev(cmd, args)
	}
}

// WrapRoutesForLoginRedirect wraps every route currently registered in the
// "routes" bus map so HTTP 3xx redirects from any non-login page to the login
// page preserve missing query parameters from the incoming request URL.
func WrapRoutesForLoginRedirect(app *core.App) error {
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok || routes == nil {
		return errors.New("routes not found in the app bus; is lariv.http_server installed?")
	}
	loginPath, err := httplib.Path(app, "users", "login")
	if err != nil {
		return err
	}
	for key, getter := range *routes {
		if getter == nil {
			continue
		}
		prev := getter
		(*routes)[key] = func(a *core.App) (httplib.Route, error) {
			route, err := prev(a)
			if err != nil {
				return httplib.Route{}, err
			}
			if route.Handler != nil {
				route.Handler = preserveLoginQuery(route.Handler, loginPath)
			}
			return route, nil
		}
	}
	return nil
}

func preserveLoginQuery(next http.Handler, loginPath string) http.Handler {
	if loginPath == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery == "" || r.Header.Get("Upgrade") != "" || isLoginPath(r.URL.Path, loginPath) {
			next.ServeHTTP(w, r)
			return
		}
		rw := &loginRedirectWriter{
			ResponseWriter: w,
			rawQuery:       r.URL.RawQuery,
			loginPath:      loginPath,
		}
		next.ServeHTTP(rw, r)
	})
}

type loginRedirectWriter struct {
	http.ResponseWriter
	rawQuery    string
	loginPath   string
	wroteHeader bool
}

func (w *loginRedirectWriter) WriteHeader(statusCode int) {
	if !w.wroteHeader {
		w.wroteHeader = true
		if statusCode >= 300 && statusCode < 400 {
			w.rewriteLocation()
		}
	}
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *loginRedirectWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.wroteHeader = true
	}
	return w.ResponseWriter.Write(p)
}

func (w *loginRedirectWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *loginRedirectWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *loginRedirectWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("http.Hijacker not supported")
	}
	return h.Hijack()
}

func (w *loginRedirectWriter) rewriteLocation() {
	loc := w.Header().Get("Location")
	if loc == "" {
		return
	}
	u, err := url.Parse(loc)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return
	}
	if !isLoginPath(u.Path, w.loginPath) {
		return
	}
	merged := mergeMissingQuery(u.RawQuery, w.rawQuery)
	if merged != u.RawQuery {
		u.RawQuery = merged
		w.Header().Set("Location", u.String())
	}
}

func isLoginPath(targetPath, loginPath string) bool {
	return targetPath == loginPath ||
		targetPath == httplib.PartialPath(loginPath) ||
		targetPath == httplib.NavPath(loginPath)
}

func mergeMissingQuery(existing, incoming string) string {
	if incoming == "" {
		return existing
	}
	if existing == "" {
		return incoming
	}
	existingValues, err := url.ParseQuery(existing)
	if err != nil {
		return existing
	}
	incomingValues, err := url.ParseQuery(incoming)
	if err != nil {
		return existing
	}
	changed := false
	for k, vals := range incomingValues {
		if _, ok := existingValues[k]; ok {
			continue
		}
		existingValues[k] = append([]string(nil), vals...)
		changed = true
	}
	if !changed {
		return existing
	}
	return existingValues.Encode()
}
