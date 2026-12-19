package lib

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"strconv"
	"strings"
	texttemplate "text/template"
	"text/template/parse"

	"github.com/lariv-in/lariv/core"
	filesystem "github.com/lariv-in/lariv/plugins/filesystem/lib"
)

const maxTemplateDepth = 32

func patchTextTemplate(ctx context.Context, app *core.App, tmpl *texttemplate.Template) error {
	if tmpl == nil || tmpl.Tree == nil || tmpl.Tree.Root == nil {
		return nil
	}
	env := newTemplateEnv(ctx, app)
	visited := make(map[string]bool)
	return env.resolveTextTree(tmpl, tmpl.Tree.Root, visited, 0)
}

func patchHTMLTemplate(ctx context.Context, app *core.App, tmpl *template.Template) error {
	if tmpl == nil || tmpl.Tree == nil || tmpl.Tree.Root == nil {
		return nil
	}
	env := newTemplateEnv(ctx, app)
	visited := make(map[string]bool)
	return env.resolveHTMLTree(tmpl, tmpl.Tree.Root, visited, 0)
}

func newTemplateEnv(ctx context.Context, app *core.App) *fsEnv {
	if ctx == nil {
		ctx = context.Background()
	}
	return &fsEnv{
		ctx:   ctx,
		app:   app,
		actor: actorFromBus(app, ctx),
	}
}

func (e *fsEnv) resolveTextTree(tmpl *texttemplate.Template, root parse.Node, visited map[string]bool, depth int) error {
	if depth > maxTemplateDepth {
		return fmt.Errorf("template nesting depth exceeded (max %d)", maxTemplateDepth)
	}
	for _, name := range collectTemplateRefs(root) {
		if visited[name] || tmpl.Lookup(name) != nil {
			continue
		}
		visited[name] = true
		src, err := e.readTemplateVNode(name)
		if err != nil {
			return fmt.Errorf("load template %q: %w", name, err)
		}
		sub, err := tmpl.New(name).Parse(src)
		if err != nil {
			return fmt.Errorf("parse template %q: %w", name, err)
		}
		if sub.Tree != nil && sub.Tree.Root != nil {
			if err := e.resolveTextTree(tmpl, sub.Tree.Root, visited, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *fsEnv) resolveHTMLTree(tmpl *template.Template, root parse.Node, visited map[string]bool, depth int) error {
	if depth > maxTemplateDepth {
		return fmt.Errorf("template nesting depth exceeded (max %d)", maxTemplateDepth)
	}
	for _, name := range collectTemplateRefs(root) {
		if visited[name] || tmpl.Lookup(name) != nil {
			continue
		}
		visited[name] = true
		src, err := e.readTemplateVNode(name)
		if err != nil {
			return fmt.Errorf("load template %q: %w", name, err)
		}
		sub, err := tmpl.New(name).Parse(src)
		if err != nil {
			return fmt.Errorf("parse template %q: %w", name, err)
		}
		if sub.Tree != nil && sub.Tree.Root != nil {
			if err := e.resolveHTMLTree(tmpl, sub.Tree.Root, visited, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// readTemplateVNode resolves positive integer names (without "/") by node ID
// and all other names as slash paths; ID lookups skip ancestor AuthorizeOpen checks.
func (e *fsEnv) readTemplateVNode(name string) (string, error) {
	pool, model, store, err := e.deps()
	if err != nil {
		return "", err
	}

	var n *filesystem.Node
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", errors.New("template name is empty")
	}
	if !strings.Contains(trimmed, "/") {
		if id, parseErr := strconv.ParseInt(trimmed, 10, 64); parseErr == nil && id > 0 {
			loaded, ok, err := filesystem.GetNode(e.ctx, model, pool, id)
			if err != nil {
				return "", err
			}
			if !ok {
				return "", errNotFound
			}
			n = &loaded
		}
	}
	if n == nil {
		loaded, _, err := e.resolvePath(trimmed, false, pool, model)
		if err != nil {
			return "", err
		}
		n = loaded
	}

	if n.IsDirectory {
		return "", errors.New("cannot use a directory as a template")
	}
	if err := filesystem.AuthorizeView(*n, e.actor); err != nil {
		return "", err
	}
	if n.FilePath == "" {
		return "", nil
	}
	rc, _, err := store.Open(e.ctx, n.FilePath)
	if err != nil {
		return "", err
	}
	defer rc.Close()

	data, err := io.ReadAll(io.LimitReader(rc, maxReadBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxReadBytes {
		return "", fmt.Errorf("template too large (max %d bytes)", maxReadBytes)
	}
	return string(data), nil
}

// collectTemplateRefs gathers {{template ...}} target names from List, If,
// Range, and With nodes (it does not descend into DefineNode bodies or BlockNode).
func collectTemplateRefs(node parse.Node) []string {
	if node == nil {
		return nil
	}
	var refs []string
	var walk func(n parse.Node)
	walk = func(n parse.Node) {
		if n == nil {
			return
		}
		switch x := n.(type) {
		case *parse.ListNode:
			if x == nil {
				return
			}
			for _, child := range x.Nodes {
				walk(child)
			}
		case *parse.IfNode:
			walk(x.List)
			walk(x.ElseList)
		case *parse.RangeNode:
			walk(x.List)
			walk(x.ElseList)
		case *parse.WithNode:
			walk(x.List)
			walk(x.ElseList)
		case *parse.TemplateNode:
			refs = append(refs, x.Name)
		}
	}
	walk(node)
	return refs
}
