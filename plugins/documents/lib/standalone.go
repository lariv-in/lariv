package lib

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	"golang.org/x/net/html"
)

const (
	standaloneMaxAssetBytes = 20 << 20  // 20 MiB per subresource
	standaloneMaxTotalBytes = 100 << 20 // 100 MiB total across one export
	standaloneMaxDepth      = 16        // CSS @import / iframe nesting cap
	standaloneMaxRedirects  = 5
	standaloneFetchTimeout  = 15 * time.Second
	// Modern desktop User-Agent so font CDNs (Google Fonts, Fontshare) serve woff2.
	standaloneUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36"
)

var extraMIMETypes = map[string]string{
	".woff2": "font/woff2",
	".woff":  "font/woff",
	".ttf":   "font/ttf",
	".otf":   "font/otf",
	".eot":   "application/vnd.ms-fontobject",
	".svg":   "image/svg+xml",
	".webp":  "image/webp",
	".avif":  "image/avif",
	".ico":   "image/x-icon",
	".png":   "image/png",
	".jpg":   "image/jpeg",
	".jpeg":  "image/jpeg",
	".gif":   "image/gif",
	".bmp":   "image/bmp",
	".css":   "text/css",
	".js":    "text/javascript",
	".mjs":   "text/javascript",
	".json":  "application/json",
	".wasm":  "application/wasm",
	".mp3":   "audio/mpeg",
	".wav":   "audio/wav",
	".ogg":   "audio/ogg",
	".mp4":   "video/mp4",
	".webm":  "video/webm",
}

type fetchedAsset struct {
	data        []byte
	contentType string
	finalURL    string
	dataURI     string
}

type standaloneBundler struct {
	ctx        context.Context
	app        *core.App
	req        *http.Request
	reqScheme  string
	reqHost    string
	client     *http.Client
	mux        *http.ServeMux
	muxBuilt   bool
	muxErr     error
	cache      map[string]*fetchedAsset
	totalBytes int64
}

// BundleStandaloneHTML rewrites rawHTML into a single self-contained HTML file
// that makes zero external network requests. External and local subresources
// (stylesheets, @import rules, CSS url() references, fonts, scripts, images,
// srcset entries, icons, media, embedded objects, SVG references, and iframes)
// are fetched and embedded inline or as base64 data URIs.
//
// Same-origin URLs are resolved in-process against routes registered on app,
// forwarding auth headers from r when provided. Navigation hyperlinks (<a href>)
// and non-fetching link hints are left intact or removed as appropriate.
func BundleStandaloneHTML(ctx context.Context, app *core.App, r *http.Request, rawHTML string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	b := newStandaloneBundler(ctx, app, r)
	baseURL := b.requestBaseURL()
	var activePages map[string]bool
	if baseURL != nil {
		activePages = map[string]bool{urlWithoutFragment(baseURL): true}
	}
	return b.bundleHTML(rawHTML, baseURL, 0, activePages)
}

func newStandaloneBundler(ctx context.Context, app *core.App, r *http.Request) *standaloneBundler {
	scheme := "https"
	host := ""
	if r != nil {
		host = r.Host
		if host == "" && r.URL != nil {
			host = r.URL.Host
		}
		if r.TLS != nil || strings.EqualFold(firstHeaderValue(r.Header.Get("X-Forwarded-Proto")), "https") {
			scheme = "https"
		} else if r.URL != nil && r.URL.Scheme != "" {
			scheme = strings.ToLower(r.URL.Scheme)
		} else {
			scheme = "http"
		}
	}

	client := &http.Client{
		Timeout: standaloneFetchTimeout,
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) >= standaloneMaxRedirects {
				return errors.New("stopped after too many redirects")
			}
			return nil
		},
	}

	return &standaloneBundler{
		ctx:       ctx,
		app:       app,
		req:       r,
		reqScheme: scheme,
		reqHost:   host,
		client:    client,
		cache:     make(map[string]*fetchedAsset),
	}
}

func (b *standaloneBundler) requestBaseURL() *url.URL {
	if b.req == nil || b.req.URL == nil {
		return nil
	}
	u := *b.req.URL
	if u.Scheme == "" {
		u.Scheme = b.reqScheme
	}
	if u.Host == "" {
		u.Host = b.reqHost
	}
	return &u
}

func (b *standaloneBundler) bundleHTML(rawHTML string, baseURL *url.URL, depth int, activePages map[string]bool) (string, error) {
	if depth > standaloneMaxDepth {
		return "", fmt.Errorf("standalone HTML nesting depth exceeded (max %d)", standaloneMaxDepth)
	}
	doc, err := html.Parse(strings.NewReader(rawHTML))
	if err != nil {
		return "", fmt.Errorf("parse html: %w", err)
	}

	if base := findBaseHref(doc); base != "" {
		if resolved, ok := b.resolveURL(baseURL, base); ok {
			baseURL = resolved
		}
	}

	if err := b.walkNode(doc, baseURL, depth, activePages); err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := html.Render(&buf, doc); err != nil {
		return "", fmt.Errorf("render standalone html: %w", err)
	}
	return buf.String(), nil
}

func findBaseHref(root *html.Node) string {
	var found string
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if found != "" {
			return
		}
		if n.Type == html.ElementNode && n.Data == "base" {
			if href, ok := getAttr(n, "href"); ok && strings.TrimSpace(href) != "" {
				found = strings.TrimSpace(href)
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(root)
	return found
}

func (b *standaloneBundler) walkNode(n *html.Node, baseURL *url.URL, depth int, activePages map[string]bool) error {
	// Snapshot children first because processing a node may replace or remove it.
	var children []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		children = append(children, c)
	}

	if n.Type == html.ElementNode {
		removed, err := b.processElement(n, baseURL, depth, activePages)
		if err != nil {
			return err
		}
		if removed {
			return nil
		}
	}

	for _, c := range children {
		if c.Parent != n {
			continue
		}
		if err := b.walkNode(c, baseURL, depth, activePages); err != nil {
			return err
		}
	}
	return nil
}

func (b *standaloneBundler) processElement(n *html.Node, baseURL *url.URL, depth int, activePages map[string]bool) (removed bool, err error) {
	// Inline style="..." attribute can appear on any HTML or SVG element.
	if styleVal, ok := getAttr(n, "style"); ok && strings.TrimSpace(styleVal) != "" {
		rewritten, err := b.rewriteCSS(styleVal, baseURL, depth, nil)
		if err != nil {
			return false, fmt.Errorf("inline style: %w", err)
		}
		setAttr(n, "style", rewritten)
	}

	// Legacy background attribute on body/table/tr/td/th.
	if bgVal, ok := getAttr(n, "background"); ok && strings.TrimSpace(bgVal) != "" {
		if uri, changed, err := b.resolveToDataURI(baseURL, bgVal, false); err != nil {
			return false, err
		} else if changed {
			setAttr(n, "background", uri)
		}
	}

	switch n.Data {
	case "link":
		return b.processLink(n, baseURL, depth)
	case "style":
		return false, b.processStyleElement(n, baseURL, depth)
	case "script":
		return false, b.processScript(n, baseURL)
	case "img":
		if err := b.inlineURLAttr(n, "src", baseURL, false, true); err != nil {
			return false, err
		}
		if err := b.inlineSrcsetAttr(n, baseURL); err != nil {
			return false, err
		}
	case "source":
		if err := b.inlineURLAttr(n, "src", baseURL, false, true); err != nil {
			return false, err
		}
		if err := b.inlineSrcsetAttr(n, baseURL); err != nil {
			return false, err
		}
	case "video":
		if err := b.inlineURLAttr(n, "src", baseURL, false, true); err != nil {
			return false, err
		}
		if err := b.inlineURLAttr(n, "poster", baseURL, false, false); err != nil {
			return false, err
		}
	case "audio", "track", "embed":
		if err := b.inlineURLAttr(n, "src", baseURL, false, true); err != nil {
			return false, err
		}
	case "input":
		if typ, _ := getAttr(n, "type"); strings.EqualFold(strings.TrimSpace(typ), "image") {
			if err := b.inlineURLAttr(n, "src", baseURL, false, false); err != nil {
				return false, err
			}
		}
	case "object":
		if err := b.inlineURLAttr(n, "data", baseURL, false, false); err != nil {
			return false, err
		}
	case "image", "feimage", "feImage":
		if err := b.inlineHrefAttrs(n, baseURL, false); err != nil {
			return false, err
		}
	case "use":
		if err := b.inlineHrefAttrs(n, baseURL, true); err != nil {
			return false, err
		}
	case "iframe":
		if err := b.processIframe(n, baseURL, depth, activePages); err != nil {
			return false, err
		}
	}
	return false, nil
}

func (b *standaloneBundler) processLink(n *html.Node, baseURL *url.URL, depth int) (removed bool, err error) {
	relRaw, _ := getAttr(n, "rel")
	rel := parseRelTokens(relRaw)

	// Pure resource hints / preloads make requests on load; once real assets are
	// inlined, removing these prevents duplicate or unnecessary requests.
	if rel["preload"] || rel["modulepreload"] || rel["prefetch"] || rel["dns-prefetch"] || rel["preconnect"] || rel["prerender"] {
		if n.Parent != nil {
			n.Parent.RemoveChild(n)
		}
		return true, nil
	}

	href, hasHref := getAttr(n, "href")
	if !hasHref || strings.TrimSpace(href) == "" || shouldSkipURL(href) {
		return false, nil
	}

	if rel["stylesheet"] {
		asset, err := b.fetch(baseURL, href, "text/css,*/*;q=0.1")
		if err != nil {
			return false, fmt.Errorf("inline stylesheet %q: %w", href, err)
		}
		cssBase, _ := url.Parse(asset.finalURL)
		if cssBase == nil {
			cssBase = baseURL
		}
		visited := map[string]bool{asset.finalURL: true}
		rewritten, err := b.rewriteCSS(string(asset.data), cssBase, depth+1, visited)
		if err != nil {
			return false, fmt.Errorf("rewrite stylesheet %q: %w", href, err)
		}
		styleNode := &html.Node{
			Type: html.ElementNode,
			Data: "style",
		}
		for _, a := range n.Attr {
			switch strings.ToLower(a.Key) {
			case "media", "title", "id", "nonce", "disabled":
				styleNode.Attr = append(styleNode.Attr, a)
			}
		}
		styleNode.AppendChild(&html.Node{
			Type: html.TextNode,
			Data: escapeStyleCloseTag(rewritten),
		})
		if n.Parent != nil {
			n.Parent.InsertBefore(styleNode, n)
			n.Parent.RemoveChild(n)
		}
		return true, nil
	}

	isIconOrManifest := rel["icon"] ||
		rel["apple-touch-icon"] ||
		rel["apple-touch-icon-precomposed"] ||
		rel["mask-icon"] ||
		rel["fluid-icon"] ||
		rel["manifest"]
	if isIconOrManifest {
		uri, changed, err := b.resolveToDataURI(baseURL, href, false)
		if err != nil {
			return false, err
		}
		if changed {
			setAttr(n, "href", uri)
			deleteAttr(n, "integrity")
			deleteAttr(n, "crossorigin")
			deleteAttr(n, "referrerpolicy")
		}
	}
	return false, nil
}

func (b *standaloneBundler) processStyleElement(n *html.Node, baseURL *url.URL, depth int) error {
	var raw strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			raw.WriteString(c.Data)
		}
	}
	if strings.TrimSpace(raw.String()) == "" {
		return nil
	}
	rewritten, err := b.rewriteCSS(raw.String(), baseURL, depth, nil)
	if err != nil {
		return fmt.Errorf("rewrite <style>: %w", err)
	}
	replaceChildren(n, &html.Node{
		Type: html.TextNode,
		Data: escapeStyleCloseTag(rewritten),
	})
	return nil
}

func (b *standaloneBundler) processScript(n *html.Node, baseURL *url.URL) error {
	src, hasSrc := getAttr(n, "src")
	if !hasSrc || strings.TrimSpace(src) == "" || shouldSkipURL(src) {
		return nil
	}
	asset, err := b.fetch(baseURL, src, "text/javascript,application/javascript,*/*;q=0.1")
	if err != nil {
		return fmt.Errorf("inline script %q: %w", src, err)
	}
	deleteAttr(n, "src")
	deleteAttr(n, "integrity")
	deleteAttr(n, "crossorigin")
	deleteAttr(n, "referrerpolicy")
	replaceChildren(n, &html.Node{
		Type: html.TextNode,
		Data: escapeScriptCloseTag(string(asset.data)),
	})
	return nil
}

func (b *standaloneBundler) processIframe(n *html.Node, baseURL *url.URL, depth int, activePages map[string]bool) error {
	src, hasSrc := getAttr(n, "src")
	if !hasSrc || strings.TrimSpace(src) == "" || shouldSkipURL(src) {
		return nil
	}
	if _, hasSrcdoc := getAttr(n, "srcdoc"); hasSrcdoc {
		deleteAttr(n, "src")
		return nil
	}
	resolved, ok := b.resolveURL(baseURL, src)
	if !ok {
		return nil
	}
	key := urlWithoutFragment(resolved)
	if activePages[key] {
		return fmt.Errorf("circular iframe reference to %q", key)
	}
	asset, err := b.fetch(baseURL, src, "text/html,*/*;q=0.1")
	if err != nil {
		return fmt.Errorf("inline iframe %q: %w", src, err)
	}
	childBase, _ := url.Parse(asset.finalURL)
	if childBase == nil {
		childBase = resolved
	}
	nextPages := make(map[string]bool, len(activePages)+1)
	for k, v := range activePages {
		nextPages[k] = v
	}
	nextPages[key] = true
	nextPages[asset.finalURL] = true

	ct := normalizeMIME(asset.contentType, asset.finalURL, asset.data)
	var srcdoc string
	if ct == "text/html" || ct == "application/xhtml+xml" {
		srcdoc, err = b.bundleHTML(string(asset.data), childBase, depth+1, nextPages)
		if err != nil {
			return fmt.Errorf("bundle iframe %q: %w", src, err)
		}
	} else {
		// Non-HTML iframe target (e.g. PDF/SVG/image): embed via data URI inside src.
		setAttr(n, "src", b.dataURIForAsset(asset))
		return nil
	}
	deleteAttr(n, "src")
	setAttr(n, "srcdoc", srcdoc)
	return nil
}

func (b *standaloneBundler) inlineURLAttr(n *html.Node, key string, baseURL *url.URL, preserveFragment, stripCORS bool) error {
	val, ok := getAttr(n, key)
	if !ok || strings.TrimSpace(val) == "" {
		return nil
	}
	uri, changed, err := b.resolveToDataURI(baseURL, val, preserveFragment)
	if err != nil {
		return err
	}
	if changed {
		setAttr(n, key, uri)
		if stripCORS {
			deleteAttr(n, "crossorigin")
			deleteAttr(n, "integrity")
			deleteAttr(n, "referrerpolicy")
		}
	}
	return nil
}

func (b *standaloneBundler) inlineHrefAttrs(n *html.Node, baseURL *url.URL, preserveFragment bool) error {
	for i := range n.Attr {
		a := &n.Attr[i]
		isHref := a.Key == "href" || a.Key == "xlink:href"
		if !isHref || strings.TrimSpace(a.Val) == "" {
			continue
		}
		uri, changed, err := b.resolveToDataURI(baseURL, a.Val, preserveFragment)
		if err != nil {
			return err
		}
		if changed {
			a.Val = uri
		}
	}
	return nil
}

func (b *standaloneBundler) inlineSrcsetAttr(n *html.Node, baseURL *url.URL) error {
	srcset, ok := getAttr(n, "srcset")
	if !ok || strings.TrimSpace(srcset) == "" {
		return nil
	}
	candidates := parseSrcset(srcset)
	if len(candidates) == 0 {
		return nil
	}
	out := make([]string, 0, len(candidates))
	changed := false
	for _, cand := range candidates {
		uri, didChange, err := b.resolveToDataURI(baseURL, cand.url, false)
		if err != nil {
			return err
		}
		if didChange {
			changed = true
			cand.url = uri
		}
		if cand.descriptor != "" {
			out = append(out, cand.url+" "+cand.descriptor)
		} else {
			out = append(out, cand.url)
		}
	}
	if changed {
		setAttr(n, "srcset", strings.Join(out, ", "))
		deleteAttr(n, "crossorigin")
		deleteAttr(n, "integrity")
		deleteAttr(n, "referrerpolicy")
	}
	return nil
}

func (b *standaloneBundler) resolveToDataURI(baseURL *url.URL, raw string, preserveFragment bool) (uri string, changed bool, err error) {
	trimmed := strings.TrimSpace(raw)
	if shouldSkipURL(trimmed) {
		return raw, false, nil
	}
	fragment := ""
	if preserveFragment {
		if idx := strings.IndexByte(trimmed, '#'); idx >= 0 {
			fragment = trimmed[idx:]
			if idx == 0 {
				return raw, false, nil
			}
		}
	}
	asset, err := b.fetch(baseURL, trimmed, "*/*")
	if err != nil {
		return "", false, err
	}
	return b.dataURIForAsset(asset) + fragment, true, nil
}

func (b *standaloneBundler) dataURIForAsset(a *fetchedAsset) string {
	if a.dataURI != "" {
		return a.dataURI
	}
	mimeType := normalizeMIME(a.contentType, a.finalURL, a.data)
	a.dataURI = "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(a.data)
	return a.dataURI
}

func (b *standaloneBundler) resolveURL(baseURL *url.URL, raw string) (*url.URL, bool) {
	trimmed := strings.TrimSpace(raw)
	if shouldSkipURL(trimmed) {
		return nil, false
	}
	if strings.HasPrefix(trimmed, "//") {
		scheme := b.reqScheme
		if baseURL != nil && baseURL.Scheme != "" {
			scheme = baseURL.Scheme
		}
		trimmed = scheme + ":" + trimmed
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, false
	}
	if baseURL != nil {
		parsed = baseURL.ResolveReference(parsed)
	}
	if parsed.Scheme != "" && parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, false
	}
	return parsed, true
}

func (b *standaloneBundler) isSameOrigin(u *url.URL) bool {
	if u.Host == "" {
		return true
	}
	if b.reqHost == "" {
		return false
	}
	return strings.EqualFold(u.Host, b.reqHost) && (u.Scheme == "" || strings.EqualFold(u.Scheme, b.reqScheme))
}

func (b *standaloneBundler) fetch(baseURL *url.URL, rawURL, accept string) (*fetchedAsset, error) {
	resolved, ok := b.resolveURL(baseURL, rawURL)
	if !ok {
		return nil, fmt.Errorf("unsupported or invalid URL %q", rawURL)
	}
	if resolved.Scheme == "" && !b.isSameOrigin(resolved) {
		return nil, fmt.Errorf("cannot resolve relative URL %q without base URL", rawURL)
	}
	cacheKey := urlWithoutFragment(resolved)
	if cached, found := b.cache[cacheKey]; found {
		return cached, nil
	}

	var asset *fetchedAsset
	var err error
	if b.isSameOrigin(resolved) && b.app != nil {
		asset, err = b.fetchInProcess(resolved, accept)
	} else {
		asset, err = b.fetchHTTP(resolved, accept)
	}
	if err != nil {
		return nil, err
	}
	if b.totalBytes+int64(len(asset.data)) > standaloneMaxTotalBytes {
		return nil, fmt.Errorf("standalone export exceeded maximum total size (%d bytes)", standaloneMaxTotalBytes)
	}
	b.totalBytes += int64(len(asset.data))
	b.cache[cacheKey] = asset
	return asset, nil
}

func (b *standaloneBundler) buildMux() (*http.ServeMux, error) {
	if b.muxBuilt {
		return b.mux, b.muxErr
	}
	b.muxBuilt = true
	if b.app == nil {
		b.muxErr = errors.New("app is nil")
		return nil, b.muxErr
	}
	routes, ok := b.app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok || routes == nil {
		b.muxErr = errors.New("routes not found in app bus")
		return nil, b.muxErr
	}
	mux := http.NewServeMux()
	for name, getter := range *routes {
		if getter == nil {
			continue
		}
		route, err := getter(b.app)
		if err != nil {
			b.muxErr = fmt.Errorf("build route %q: %w", name, err)
			return nil, b.muxErr
		}
		if route.Handler == nil {
			continue
		}
		mux.Handle(route.String(), route.Handler)
	}
	b.mux = mux
	return mux, nil
}

func (b *standaloneBundler) fetchInProcess(target *url.URL, accept string) (*fetchedAsset, error) {
	mux, err := b.buildMux()
	if err != nil {
		return nil, err
	}

	cur := *target
	cur.Fragment = ""
	for range standaloneMaxRedirects {
		reqTarget := cur.RequestURI()
		if !strings.HasPrefix(reqTarget, "/") {
			reqTarget = "/" + reqTarget
		}
		subReq, err := http.NewRequestWithContext(b.ctx, http.MethodGet, reqTarget, nil)
		if err != nil {
			return nil, fmt.Errorf("build request for %q: %w", cur.String(), err)
		}
		if accept != "" {
			subReq.Header.Set("Accept", accept)
		}
		if b.req != nil {
			if cookie := b.req.Header.Get("Cookie"); cookie != "" {
				subReq.Header.Set("Cookie", cookie)
			}
			if auth := b.req.Header.Get("Authorization"); auth != "" {
				subReq.Header.Set("Authorization", auth)
			}
			subReq.Host = b.req.Host
		}
		ctx := httplib.ContextWithApp(subReq.Context(), b.app)
		ctx = httplib.ContextWithRequestPath(ctx, subReq.URL.Path)

		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, subReq.WithContext(ctx))
		res := rec.Result()
		data, readErr := readLimited(res.Body, standaloneMaxAssetBytes)
		_ = res.Body.Close()
		if readErr != nil {
			return nil, fmt.Errorf("read %q: %w", cur.String(), readErr)
		}

		if res.StatusCode >= 300 && res.StatusCode < 400 {
			loc := strings.TrimSpace(res.Header.Get("Location"))
			if loc == "" {
				return nil, fmt.Errorf("redirect without Location for %q", cur.String())
			}
			next, ok := b.resolveURL(&cur, loc)
			if !ok {
				return nil, fmt.Errorf("invalid redirect Location %q for %q", loc, cur.String())
			}
			if !b.isSameOrigin(next) {
				return b.fetchHTTP(next, accept)
			}
			cur = *next
			cur.Fragment = ""
			continue
		}
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			return nil, fmt.Errorf("fetch %q returned HTTP %d", cur.String(), res.StatusCode)
		}
		return &fetchedAsset{
			data:        data,
			contentType: res.Header.Get("Content-Type"),
			finalURL:    cur.String(),
		}, nil
	}
	return nil, fmt.Errorf("too many redirects fetching %q", target.String())
}

func (b *standaloneBundler) fetchHTTP(target *url.URL, accept string) (*fetchedAsset, error) {
	u := *target
	u.Fragment = ""
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("unsupported URL scheme %q in %q", u.Scheme, target.String())
	}
	req, err := http.NewRequestWithContext(b.ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("build request for %q: %w", u.String(), err)
	}
	req.Header.Set("User-Agent", standaloneUserAgent)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch %q: %w", u.String(), err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("fetch %q returned HTTP %d", u.String(), resp.StatusCode)
	}
	data, err := readLimited(resp.Body, standaloneMaxAssetBytes)
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", u.String(), err)
	}
	finalURL := u.String()
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = urlWithoutFragment(resp.Request.URL)
	}
	return &fetchedAsset{
		data:        data,
		contentType: resp.Header.Get("Content-Type"),
		finalURL:    finalURL,
	}, nil
}

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("asset exceeds maximum size (%d bytes)", limit)
	}
	return data, nil
}

// rewriteCSS recursively resolves @import rules and url(...) references in css
// while skipping comments and string literals.
func (b *standaloneBundler) rewriteCSS(css string, baseURL *url.URL, depth int, visited map[string]bool) (string, error) {
	if depth > standaloneMaxDepth {
		return "", fmt.Errorf("CSS @import nesting depth exceeded (max %d)", standaloneMaxDepth)
	}

	var out strings.Builder
	out.Grow(len(css))
	n := len(css)
	i := 0
	for i < n {
		// Copy CSS comments verbatim without resolving anything inside them.
		if i+1 < n && css[i] == '/' && css[i+1] == '*' {
			end := strings.Index(css[i+2:], "*/")
			if end < 0 {
				out.WriteString(css[i:])
				break
			}
			out.WriteString(css[i : i+2+end+2])
			i += 2 + end + 2
			continue
		}

		// Copy quoted strings verbatim.
		if css[i] == '"' || css[i] == '\'' {
			end := scanCSSString(css, i)
			out.WriteString(css[i:end])
			i = end
			continue
		}

		// Handle @import rules.
		if css[i] == '@' && hasPrefixFoldAt(css, i, "@import") && (i+7 >= n || !isCSSIdentChar(css[i+7])) {
			replacement, nextIdx, matched, err := b.rewriteCSSImport(css, i, baseURL, depth, visited)
			if err != nil {
				return "", err
			}
			if matched {
				out.WriteString(replacement)
				i = nextIdx
				continue
			}
		}

		// Handle url(...) functions.
		if (css[i] == 'u' || css[i] == 'U') &&
			hasPrefixFoldAt(css, i, "url(") &&
			(i == 0 || !isCSSIdentChar(css[i-1])) {
			rawURL, endIdx, ok := parseCSSURLFunc(css, i)
			if ok {
				uri, changed, err := b.resolveToDataURI(baseURL, rawURL, false)
				if err != nil {
					return "", err
				}
				if changed {
					out.WriteString(`url("`)
					out.WriteString(uri)
					out.WriteString(`")`)
				} else {
					out.WriteString(css[i:endIdx])
				}
				i = endIdx
				continue
			}
		}

		out.WriteByte(css[i])
		i++
	}
	return out.String(), nil
}

func (b *standaloneBundler) rewriteCSSImport(css string, start int, baseURL *url.URL, depth int, visited map[string]bool) (replacement string, nextIdx int, matched bool, err error) {
	n := len(css)
	j := skipCSSSpaceAndComments(css, start+len("@import"))
	if j >= n {
		return "", start, false, nil
	}

	var importURL string
	if css[j] == '"' || css[j] == '\'' {
		end := scanCSSString(css, j)
		importURL = unescapeCSSString(css[j+1 : end-1])
		j = end
	} else if hasPrefixFoldAt(css, j, "url(") {
		raw, end, ok := parseCSSURLFunc(css, j)
		if !ok {
			return "", start, false, nil
		}
		importURL = raw
		j = end
	} else {
		return "", start, false, nil
	}

	// Scan the rest of the @import rule up to ';'.
	condStart := j
	for j < n && css[j] != ';' {
		if j+1 < n && css[j] == '/' && css[j+1] == '*' {
			end := strings.Index(css[j+2:], "*/")
			if end < 0 {
				j = n
				break
			}
			j += 2 + end + 2
			continue
		}
		if css[j] == '"' || css[j] == '\'' {
			j = scanCSSString(css, j)
			continue
		}
		j++
	}
	cond := strings.TrimSpace(css[condStart:j])
	if j < n && css[j] == ';' {
		j++
	}

	if shouldSkipURL(importURL) {
		return css[start:j], j, true, nil
	}

	resolved, ok := b.resolveURL(baseURL, importURL)
	if !ok {
		return "", start, false, fmt.Errorf("invalid @import URL %q", importURL)
	}
	key := urlWithoutFragment(resolved)
	if visited[key] {
		return "", j, true, nil
	}

	asset, err := b.fetch(baseURL, importURL, "text/css,*/*;q=0.1")
	if err != nil {
		return "", start, false, fmt.Errorf("inline @import %q: %w", importURL, err)
	}
	childVisited := make(map[string]bool, len(visited)+2)
	for k, v := range visited {
		childVisited[k] = v
	}
	childVisited[key] = true
	childVisited[asset.finalURL] = true

	childBase, _ := url.Parse(asset.finalURL)
	if childBase == nil {
		childBase = resolved
	}
	inlined, err := b.rewriteCSS(string(asset.data), childBase, depth+1, childVisited)
	if err != nil {
		return "", start, false, fmt.Errorf("rewrite @import %q: %w", importURL, err)
	}
	return wrapCSSImportConditions(inlined, cond), j, true, nil
}

func wrapCSSImportConditions(css, cond string) string {
	cond = strings.TrimSpace(cond)
	if cond == "" {
		return css
	}
	hasLayer := false
	layerName := ""
	supportsCond := ""

	rest := cond
	if hasPrefixFoldAt(rest, 0, "layer") {
		after := rest[len("layer"):]
		if len(after) == 0 || unicode.IsSpace(rune(after[0])) {
			hasLayer = true
			rest = strings.TrimSpace(after)
		} else if after[0] == '(' {
			if closeIdx := findMatchingParen(after, 0); closeIdx > 0 {
				hasLayer = true
				layerName = strings.TrimSpace(after[1:closeIdx])
				rest = strings.TrimSpace(after[closeIdx+1:])
			}
		}
	}
	if hasPrefixFoldAt(rest, 0, "supports(") {
		after := rest[len("supports"):]
		if closeIdx := findMatchingParen(after, 0); closeIdx > 0 {
			supportsCond = strings.TrimSpace(after[1:closeIdx])
			rest = strings.TrimSpace(after[closeIdx+1:])
		}
	}

	media := strings.TrimSpace(rest)
	if media != "" && !strings.EqualFold(media, "all") {
		css = "@media " + media + " {\n" + css + "\n}"
	}
	if supportsCond != "" {
		if strings.HasPrefix(supportsCond, "(") {
			css = "@supports " + supportsCond + " {\n" + css + "\n}"
		} else {
			css = "@supports (" + supportsCond + ") {\n" + css + "\n}"
		}
	}
	if hasLayer {
		if layerName != "" {
			css = "@layer " + layerName + " {\n" + css + "\n}"
		} else {
			css = "@layer {\n" + css + "\n}"
		}
	}
	return css
}

func parseCSSURLFunc(css string, start int) (rawURL string, endIdx int, ok bool) {
	n := len(css)
	i := skipCSSSpaceAndComments(css, start+len("url("))
	if i >= n {
		return "", start, false
	}
	if css[i] == '"' || css[i] == '\'' {
		end := scanCSSString(css, i)
		if end > n || css[end-1] != css[i] {
			return "", start, false
		}
		val := unescapeCSSString(css[i+1 : end-1])
		j := skipCSSSpaceAndComments(css, end)
		if j >= n || css[j] != ')' {
			return "", start, false
		}
		return val, j + 1, true
	}
	var buf strings.Builder
	for i < n && css[i] != ')' {
		if css[i] == '\\' && i+1 < n {
			buf.WriteByte(css[i+1])
			i += 2
			continue
		}
		buf.WriteByte(css[i])
		i++
	}
	if i >= n || css[i] != ')' {
		return "", start, false
	}
	return strings.TrimSpace(buf.String()), i + 1, true
}

func scanCSSString(s string, start int) int {
	quote := s[start]
	i := start + 1
	for i < len(s) {
		if s[i] == '\\' && i+1 < len(s) {
			i += 2
			continue
		}
		if s[i] == quote {
			return i + 1
		}
		i++
	}
	return len(s)
}

func unescapeCSSString(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func skipCSSSpaceAndComments(s string, i int) int {
	n := len(s)
	for i < n {
		if s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' || s[i] == '\f' {
			i++
			continue
		}
		if i+1 < n && s[i] == '/' && s[i+1] == '*' {
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return n
			}
			i += 2 + end + 2
			continue
		}
		break
	}
	return i
}

func findMatchingParen(s string, openIdx int) int {
	depth := 0
	for i := openIdx; i < len(s); i++ {
		switch s[i] {
		case '"', '\'':
			i = scanCSSString(s, i) - 1
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func hasPrefixFoldAt(s string, i int, prefix string) bool {
	if i+len(prefix) > len(s) {
		return false
	}
	return strings.EqualFold(s[i:i+len(prefix)], prefix)
}

func isCSSIdentChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_'
}

type srcsetCandidate struct {
	url        string
	descriptor string
}

// parseSrcset parses an HTML srcset attribute according to the image candidate
// string rules (preserving commas inside URLs when followed by descriptors).
func parseSrcset(input string) []srcsetCandidate {
	var out []srcsetCandidate
	n := len(input)
	i := 0
	for i < n {
		for i < n && (isHTMLSpace(input[i]) || input[i] == ',') {
			i++
		}
		if i >= n {
			break
		}
		urlStart := i
		for i < n && !isHTMLSpace(input[i]) {
			i++
		}
		rawURL := input[urlStart:i]
		if strings.HasSuffix(rawURL, ",") {
			rawURL = strings.TrimRight(rawURL, ",")
			if rawURL != "" {
				out = append(out, srcsetCandidate{url: rawURL})
			}
			continue
		}
		for i < n && isHTMLSpace(input[i]) {
			i++
		}
		descStart := i
		inParens := false
		for i < n {
			c := input[i]
			if c == '(' {
				inParens = true
			} else if c == ')' {
				inParens = false
			} else if c == ',' && !inParens {
				break
			}
			i++
		}
		desc := strings.TrimSpace(input[descStart:i])
		if rawURL != "" {
			out = append(out, srcsetCandidate{url: rawURL, descriptor: desc})
		}
		if i < n && input[i] == ',' {
			i++
		}
	}
	return out
}

func isHTMLSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

func shouldSkipURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return true
	}
	lower := strings.ToLower(trimmed)
	for _, prefix := range []string{
		"data:", "blob:", "about:", "javascript:", "mailto:", "tel:", "cid:", "urn:",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func urlWithoutFragment(u *url.URL) string {
	cp := *u
	cp.Fragment = ""
	return cp.String()
}

func normalizeMIME(headerVal, finalURL string, data []byte) string {
	if headerVal != "" {
		if mt, _, err := mime.ParseMediaType(headerVal); err == nil {
			mt = strings.ToLower(strings.TrimSpace(mt))
			if mt != "" && mt != "application/octet-stream" {
				return mt
			}
		}
	}
	ext := ""
	if u, err := url.Parse(finalURL); err == nil {
		ext = strings.ToLower(path.Ext(u.Path))
	}
	if ext != "" {
		if mt, ok := extraMIMETypes[ext]; ok {
			return mt
		}
		if mt := mime.TypeByExtension(ext); mt != "" {
			if parsed, _, err := mime.ParseMediaType(mt); err == nil && parsed != "" {
				return strings.ToLower(parsed)
			}
		}
	}
	detected := http.DetectContentType(data)
	if parsed, _, err := mime.ParseMediaType(detected); err == nil && parsed != "" {
		return strings.ToLower(parsed)
	}
	return "application/octet-stream"
}

func parseRelTokens(raw string) map[string]bool {
	out := make(map[string]bool)
	for _, tok := range strings.Fields(strings.ToLower(raw)) {
		out[tok] = true
	}
	return out
}

func firstHeaderValue(v string) string {
	if idx := strings.IndexByte(v, ','); idx >= 0 {
		v = v[:idx]
	}
	return strings.TrimSpace(v)
}

func escapeScriptCloseTag(s string) string {
	return replaceTagCloseFold(s, "</script", `<\/script`)
}

func escapeStyleCloseTag(s string) string {
	return replaceTagCloseFold(s, "</style", `\3c/style`)
}

func replaceTagCloseFold(s, needle, replacement string) string {
	n := len(needle)
	if len(s) < n {
		return s
	}
	var out strings.Builder
	last := 0
	for i := 0; i <= len(s)-n; i++ {
		if hasPrefixFoldAt(s, i, needle) {
			if i+n == len(s) || isHTMLSpace(s[i+n]) || s[i+n] == '>' || s[i+n] == '/' {
				out.WriteString(s[last:i])
				out.WriteString(replacement)
				last = i + n
				i += n - 1
			}
		}
	}
	if last == 0 {
		return s
	}
	out.WriteString(s[last:])
	return out.String()
}

func getAttr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

func setAttr(n *html.Node, key, val string) {
	for i := range n.Attr {
		if n.Attr[i].Key == key {
			n.Attr[i].Val = val
			return
		}
	}
	n.Attr = append(n.Attr, html.Attribute{Key: key, Val: val})
}

func deleteAttr(n *html.Node, key string) {
	out := n.Attr[:0]
	for _, a := range n.Attr {
		if a.Key == key {
			continue
		}
		out = append(out, a)
	}
	n.Attr = out
}

func replaceChildren(parent, newChild *html.Node) {
	for c := parent.FirstChild; c != nil; {
		next := c.NextSibling
		parent.RemoveChild(c)
		c = next
	}
	parent.AppendChild(newChild)
}
