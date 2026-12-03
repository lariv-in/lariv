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

	defaultSpecs := []ColumnSpec{
		{Key: "name", Label: "Name", Default: true},
		{Key: "city", Label: "City", Default: true},
		{Key: "email", Label: "Email"},
	}

	t.Run("explicit defaults used when raw is empty", func(t *testing.T) {
		opts, enabled, encoded := ParseColumns("", defaultSpecs)
		if encoded != "" {
			t.Fatalf("encoded = %q, want empty", encoded)
		}
		if !enabled["name"] || !enabled["city"] || enabled["email"] {
			t.Fatalf("unexpected enabled map: %#v", enabled)
		}
		if !opts[0].Default || !opts[1].Default || opts[2].Default {
			t.Fatalf("unexpected Default flags: %#v", opts)
		}
		if !opts[0].Enabled || !opts[1].Enabled || opts[2].Enabled {
			t.Fatalf("unexpected Enabled flags: %#v", opts)
		}
	})

	t.Run("explicit defaults matched clears encoded", func(t *testing.T) {
		_, enabled, encoded := ParseColumns("city,name", defaultSpecs)
		if encoded != "" {
			t.Fatalf("encoded = %q, want empty", encoded)
		}
		if !enabled["name"] || !enabled["city"] || enabled["email"] {
			t.Fatalf("unexpected enabled map: %#v", enabled)
		}
	})

	t.Run("enabling all when subset is default keeps encoded", func(t *testing.T) {
		_, enabled, encoded := ParseColumns("name,city,email", defaultSpecs)
		if encoded != "name,city,email" {
			t.Fatalf("encoded = %q, want name,city,email", encoded)
		}
		if !enabled["name"] || !enabled["city"] || !enabled["email"] {
			t.Fatalf("unexpected enabled map: %#v", enabled)
		}
	})

	t.Run("all unknown falls back to explicit defaults", func(t *testing.T) {
		_, enabled, encoded := ParseColumns("bogus", defaultSpecs)
		if encoded != "" {
			t.Fatalf("encoded = %q, want empty", encoded)
		}
		if !enabled["name"] || !enabled["city"] || enabled["email"] {
			t.Fatalf("unexpected enabled map: %#v", enabled)
		}
	})
}

func TestDefaultColumns(t *testing.T) {
	t.Parallel()
	if got := DefaultColumns([]ColumnSpec{
		{Key: "name", Label: "Name"},
		{Key: "city", Label: "City"},
	}); got != "" {
		t.Fatalf("DefaultColumns(none marked) = %q, want empty", got)
	}
	if got := DefaultColumns([]ColumnSpec{
		{Key: "name", Label: "Name", Default: true},
		{Key: "city", Label: "City", Default: true},
	}); got != "" {
		t.Fatalf("DefaultColumns(all marked) = %q, want empty", got)
	}
	if got := DefaultColumns([]ColumnSpec{
		{Key: "name", Label: "Name", Default: true},
		{Key: "city", Label: "City"},
		{Key: "email", Label: "Email", Default: true},
	}); got != "name,email" {
		t.Fatalf("DefaultColumns(subset) = %q, want name,email", got)
	}
}
