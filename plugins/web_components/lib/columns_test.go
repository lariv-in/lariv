package lib

import "testing"

func TestParseColumns(t *testing.T) {
	t.Parallel()
	specs := []ColumnSpec{
		{Key: "name", Label: "Name"},
		{Key: "city", Label: "City"},
		{Key: "email", Label: "Email"},
	}

	t.Run("empty defaults to all enabled", func(t *testing.T) {
		opts, enabled, encoded := ParseColumns("", specs)
		if encoded != "" {
			t.Fatalf("encoded = %q, want empty", encoded)
		}
		if len(opts) != 3 {
			t.Fatalf("len(opts) = %d, want 3", len(opts))
		}
		for _, o := range opts {
			if !o.Enabled || !enabled[o.Key] {
				t.Errorf("expected %s to be enabled", o.Key)
			}
		}
	})

	t.Run("subset enables only matching keys in spec order", func(t *testing.T) {
		opts, enabled, encoded := ParseColumns(" email , unknown , name ", specs)
		if encoded != "name,email" {
			t.Fatalf("encoded = %q, want name,email", encoded)
		}
		if !enabled["name"] || enabled["city"] || !enabled["email"] {
			t.Fatalf("unexpected enabled map: %#v", enabled)
		}
		if !opts[0].Enabled || opts[1].Enabled || !opts[2].Enabled {
			t.Fatalf("unexpected options: %#v", opts)
		}
	})

	t.Run("all selected clears encoded", func(t *testing.T) {
		_, _, encoded := ParseColumns("name,city,email", specs)
		if encoded != "" {
			t.Fatalf("encoded = %q, want empty", encoded)
		}
	})

	t.Run("all unknown falls back to all enabled", func(t *testing.T) {
		_, enabled, encoded := ParseColumns("bogus", specs)
		if encoded != "" {
			t.Fatalf("encoded = %q, want empty", encoded)
		}
		if !enabled["name"] || !enabled["city"] || !enabled["email"] {
			t.Fatalf("unexpected enabled map: %#v", enabled)
		}
	})
}
