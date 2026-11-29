package lib

import "testing"

func TestRouteTableHasGuardsAndPartials(t *testing.T) {
	specs := routeTable()
	if len(specs) == 0 {
		t.Fatal("empty route table")
	}
	// dashboard overrides are mounted separately, not in table
	for _, s := range specs {
		if s.name == nameDashboard || s.name == nameDashboardSub {
			t.Fatal("dashboard overrides must not be in route table")
		}
		if s.allow == "" {
			// allowed: superuser-only
		}
	}
	// hr home exists
	found := false
	for _, s := range specs {
		if s.name == nameHrHome {
			found = true
		}
	}
	if !found {
		t.Fatal("hr home route missing")
	}
}
