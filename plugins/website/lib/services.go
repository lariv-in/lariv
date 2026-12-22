package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/lariv-in/lariv/core"
)

// RouteInfo is the bus-safe representation of a website DBRoute and its reference VNode IDs.
type RouteInfo struct {
	ID           int64   `json:"id"`
	Path         string  `json:"path"`
	PageID       int64   `json:"page_id"`
	IsActive     bool    `json:"is_active"`
	Theme        string  `json:"theme"`
	RouteType    string  `json:"route_type,omitempty"`
	IndexVNodeID *int64  `json:"index_vnode_id,omitempty"`
	SPAMode      bool    `json:"spa_mode,omitempty"`
	PrettyURLs   bool    `json:"pretty_urls"`
	ReferenceIDs []int64 `json:"reference_ids,omitempty"`
}

// CreateRouteInput configures website.services.create_route.
type CreateRouteInput struct {
	Path   string
	PageID int64
	// IsActive defaults to true when nil.
	IsActive *bool
	Theme    string
	// RouteType defaults to RouteTypePage when empty.
	RouteType    string
	IndexVNodeID *int64
	SPAMode      bool
	// PrettyURLs defaults to true when nil.
	PrettyURLs   *bool
	ReferenceIDs []int64
}

// UpdateRouteInput configures website.services.update_route.
// Nil pointer fields leave the existing route column unchanged.
type UpdateRouteInput struct {
	ID           int64
	Path         *string
	PageID       *int64
	IsActive     *bool
	Theme        *string
	RouteType    *string
	IndexVNodeID *int64
	SPAMode      *bool
	PrettyURLs   *bool
	// ReferenceIDs replaces all linked reference VNodes when non-nil.
	ReferenceIDs *[]int64
}

// Bus service signatures published under website.services.*.
type (
	// CreateRouteFunc creates a DBRoute and its reference links, returning the new ID.
	CreateRouteFunc = func(context.Context, CreateRouteInput) (int64, error)
	// UpdateRouteFunc partially updates a DBRoute and optionally replaces its references.
	UpdateRouteFunc = func(context.Context, UpdateRouteInput) (int64, error)
	// GetRouteFunc loads a RouteInfo and its sorted ReferenceIDs by route ID.
	GetRouteFunc = func(context.Context, int64) (RouteInfo, error)
	// SearchRoutesFunc queries routes via Lucene syntax (limit defaults to 20, capped at 100).
	// Note: ReferenceIDs is omitted from search results.
	SearchRoutesFunc = func(context.Context, string, int) ([]RouteInfo, error)
	// DeleteRouteFunc deletes a DBRoute (cascading references) and evicts it from RouteCache.
	DeleteRouteFunc = func(context.Context, int64) error
)

func installServices(app *core.App) {
	app.SetItem(CreateRouteFunc(func(ctx context.Context, in CreateRouteInput) (int64, error) {
		p := strings.TrimSpace(in.Path)
		if p == "" {
			return 0, errors.New("path is required")
		}
		if in.PageID <= 0 {
			return 0, errors.New("page_id must be a positive integer")
		}
		routeType := NormalizeRouteType(strings.TrimSpace(in.RouteType))
		node, err := fsGetNode(ctx, app, in.PageID)
		if routeType == RouteTypeDirectory {
			if err != nil || !node.IsDirectory {
				return 0, fmt.Errorf("page_id %d is not a valid directory VNode", in.PageID)
			}
		} else if err != nil || node.IsDirectory {
			return 0, fmt.Errorf("page_id %d is not a valid file VNode", in.PageID)
		}
		var indexID *int64
		if in.IndexVNodeID != nil && *in.IndexVNodeID > 0 {
			idxNode, err := fsGetNode(ctx, app, *in.IndexVNodeID)
			if err != nil || idxNode.IsDirectory {
				return 0, fmt.Errorf("index_vnode_id %d is not a valid file VNode", *in.IndexVNodeID)
			}
			v := *in.IndexVNodeID
			indexID = &v
		}
		for _, rid := range in.ReferenceIDs {
			if rid <= 0 {
				return 0, errors.New("reference_ids must contain positive integers")
			}
		}
		active := true
		if in.IsActive != nil {
			active = *in.IsActive
		}
		prettyURLs := true
		if in.PrettyURLs != nil {
			prettyURLs = *in.PrettyURLs
		}
		route, err := createRoute(ctx, app, p, in.PageID, active, strings.TrimSpace(in.Theme), in.ReferenceIDs, RouteOptions{
			RouteType:    routeType,
			IndexVNodeID: indexID,
			SPAMode:      in.SPAMode,
			PrettyURLs:   prettyURLs,
		})
		if err != nil {
			return 0, err
		}
		return route.ID, nil
	}), busNamespace, "services", "create_route")

	app.SetItem(UpdateRouteFunc(func(ctx context.Context, in UpdateRouteInput) (int64, error) {
		if in.ID <= 0 {
			return 0, errors.New("id must be a positive integer")
		}
		existing, err := getRoute(ctx, app, in.ID)
		if err != nil {
			return 0, err
		}
		refs, err := getRouteReferences(ctx, app, in.ID)
		if err != nil {
			return 0, err
		}
		p := existing.Path
		if in.Path != nil {
			p = strings.TrimSpace(*in.Path)
			if p == "" {
				return 0, errors.New("path cannot be empty")
			}
		}
		routeType := NormalizeRouteType(existing.RouteType)
		if in.RouteType != nil {
			routeType = NormalizeRouteType(strings.TrimSpace(*in.RouteType))
		}
		pageID := existing.PageID
		if in.PageID != nil {
			if *in.PageID <= 0 {
				return 0, errors.New("page_id must be a positive integer")
			}
			pageID = *in.PageID
		}
		node, err := fsGetNode(ctx, app, pageID)
		if routeType == RouteTypeDirectory {
			if err != nil || !node.IsDirectory {
				return 0, fmt.Errorf("page_id %d is not a valid directory VNode", pageID)
			}
		} else if err != nil || node.IsDirectory {
			return 0, fmt.Errorf("page_id %d is not a valid file VNode", pageID)
		}
		indexID := existing.IndexVNodeID
		if in.IndexVNodeID != nil {
			if *in.IndexVNodeID <= 0 {
				indexID = nil
			} else {
				idxNode, err := fsGetNode(ctx, app, *in.IndexVNodeID)
				if err != nil || idxNode.IsDirectory {
					return 0, fmt.Errorf("index_vnode_id %d is not a valid file VNode", *in.IndexVNodeID)
				}
				v := *in.IndexVNodeID
				indexID = &v
			}
		}
		spaMode := existing.SPAMode
		if in.SPAMode != nil {
			spaMode = *in.SPAMode
		}
		prettyURLs := existing.PrettyURLs
		if in.PrettyURLs != nil {
			prettyURLs = *in.PrettyURLs
		}
		active := existing.IsActive
		if in.IsActive != nil {
			active = *in.IsActive
		}
		theme := existing.Theme
		if in.Theme != nil {
			theme = strings.TrimSpace(*in.Theme)
		}
		if in.ReferenceIDs != nil {
			for _, rid := range *in.ReferenceIDs {
				if rid <= 0 {
					return 0, errors.New("reference_ids must contain positive integers")
				}
			}
			refs = *in.ReferenceIDs
		}
		route, err := updateRoute(ctx, app, in.ID, p, pageID, active, theme, refs, RouteOptions{
			RouteType:    routeType,
			IndexVNodeID: indexID,
			SPAMode:      spaMode,
			PrettyURLs:   prettyURLs,
		})
		if err != nil {
			return 0, err
		}
		return route.ID, nil
	}), busNamespace, "services", "update_route")

	app.SetItem(GetRouteFunc(func(ctx context.Context, id int64) (RouteInfo, error) {
		if id <= 0 {
			return RouteInfo{}, errors.New("id must be a positive integer")
		}
		r, err := getRoute(ctx, app, id)
		if err != nil {
			return RouteInfo{}, err
		}
		refs, err := getRouteReferences(ctx, app, id)
		if err != nil {
			return RouteInfo{}, err
		}
		return RouteInfo{
			ID:           r.ID,
			Path:         r.Path,
			PageID:       r.PageID,
			IsActive:     r.IsActive,
			Theme:        r.Theme,
			RouteType:    NormalizeRouteType(r.RouteType),
			IndexVNodeID: r.IndexVNodeID,
			SPAMode:      r.SPAMode,
			PrettyURLs:   r.PrettyURLs,
			ReferenceIDs: refs,
		}, nil
	}), busNamespace, "services", "get_route")

	app.SetItem(SearchRoutesFunc(func(ctx context.Context, query string, limit int) ([]RouteInfo, error) {
		q := strings.TrimSpace(query)
		if q == "" {
			return nil, errors.New("query is required")
		}
		if limit <= 0 {
			limit = 20
		}
		if limit > 100 {
			limit = 100
		}
		res, err := listRoutes(ctx, app, ListRoutesFilter{
			Query:    q,
			Sort:     "Path ASC",
			Page:     1,
			PageSize: limit,
		})
		if err != nil {
			return nil, err
		}
		out := make([]RouteInfo, 0, len(res.Routes))
		for _, r := range res.Routes {
			out = append(out, RouteInfo{
				ID:           r.ID,
				Path:         r.Path,
				PageID:       r.PageID,
				IsActive:     r.IsActive,
				Theme:        r.Theme,
				RouteType:    NormalizeRouteType(r.RouteType),
				IndexVNodeID: r.IndexVNodeID,
				SPAMode:      r.SPAMode,
				PrettyURLs:   r.PrettyURLs,
			})
		}
		return out, nil
	}), busNamespace, "services", "search_routes")

	app.SetItem(DeleteRouteFunc(func(ctx context.Context, id int64) error {
		if id <= 0 {
			return errors.New("id must be a positive integer")
		}
		return deleteRoute(ctx, app, id)
	}), busNamespace, "services", "delete_route")
}
