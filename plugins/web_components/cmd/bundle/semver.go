package main

import (
	"fmt"
	"strconv"
	"strings"
)

type version struct {
	major int
	minor int
	patch int
	pre   string
	raw   string
}

// parseVersion strips build metadata (+...) and splits any prerelease tag (-...).
func parseVersion(raw string) (version, error) {
	s := raw
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	pre := ""
	if i := strings.IndexByte(s, '-'); i >= 0 {
		pre = s[i+1:]
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return version{}, fmt.Errorf("invalid version %q", raw)
	}
	nums := [3]int{}
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return version{}, fmt.Errorf("invalid version %q", raw)
		}
		nums[i] = n
	}
	return version{major: nums[0], minor: nums[1], patch: nums[2], pre: pre, raw: raw}, nil
}

func compareRelease(a, b version) int {
	if a.major != b.major {
		return cmpInt(a.major, b.major)
	}
	if a.minor != b.minor {
		return cmpInt(a.minor, b.minor)
	}
	return cmpInt(a.patch, b.patch)
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func satisfies(raw, spec string) (bool, error) {
	v, err := parseVersion(raw)
	if err != nil {
		return false, err
	}
	return satisfiesVersion(v, spec)
}

func satisfiesVersion(v version, spec string) (bool, error) {
	clauses := strings.Split(spec, "||")
	var first error
	for _, clause := range clauses {
		ok, err := satisfiesClause(v, clause)
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		if ok {
			return true, nil
		}
	}
	if first != nil && len(clauses) == 1 {
		return false, first
	}
	return false, nil
}

func satisfiesClause(v version, clause string) (bool, error) {
	comps := splitComparators(clause)
	if len(comps) == 0 {
		return false, fmt.Errorf("empty version range")
	}
	for _, comp := range comps {
		ok, err := satisfiesComparator(v, comp)
		if err != nil {
			return false, err
		}
		if !ok {
			return false, nil
		}
	}
	return true, nil
}

func splitComparators(clause string) []string {
	fields := strings.Fields(clause)
	var out []string
	for i := 0; i < len(fields); i++ {
		if opOnly(fields[i]) && i+1 < len(fields) {
			out = append(out, fields[i]+fields[i+1])
			i++
			continue
		}
		out = append(out, fields[i])
	}
	return out
}

func opOnly(s string) bool {
	switch s {
	case ">=", "<=", ">", "<", "=", "^", "~":
		return true
	default:
		return false
	}
}

// satisfiesComparator evaluates one range comparator (*, x, X, =, >, >=, <, <=, ^, ~).
// Prerelease versions never satisfy a bound without a prerelease tag.
func satisfiesComparator(v version, comp string) (bool, error) {
	comp = strings.TrimSpace(comp)
	if comp == "*" || comp == "x" || comp == "X" {
		return v.pre == "", nil
	}
	op, rest := splitOp(comp)
	bound, err := parseVersion(rest)
	if err != nil {
		return false, fmt.Errorf("invalid range %q", comp)
	}
	if v.pre != "" && bound.pre == "" {
		return false, nil
	}
	cmp := compareRelease(v, bound)
	switch op {
	case "", "=":
		return cmp == 0 && v.pre == bound.pre, nil
	case ">":
		return cmp > 0, nil
	case ">=":
		return cmp >= 0, nil
	case "<":
		return cmp < 0, nil
	case "<=":
		return cmp <= 0, nil
	case "^":
		if cmp < 0 {
			return false, nil
		}
		return compareRelease(v, caretUpper(bound)) < 0, nil
	case "~":
		if cmp < 0 {
			return false, nil
		}
		upper := version{major: bound.major, minor: bound.minor + 1}
		return compareRelease(v, upper) < 0, nil
	default:
		return false, fmt.Errorf("invalid range %q", comp)
	}
}

func caretUpper(v version) version {
	if v.major > 0 {
		return version{major: v.major + 1}
	}
	if v.minor > 0 {
		return version{major: 0, minor: v.minor + 1}
	}
	return version{patch: v.patch + 1}
}

func splitOp(spec string) (string, string) {
	for _, op := range []string{">=", "<=", ">", "<", "=", "^", "~"} {
		if strings.HasPrefix(spec, op) {
			return op, strings.TrimSpace(spec[len(op):])
		}
	}
	return "", spec
}

func satisfiesAll(raw string, specs []string) (bool, error) {
	for _, spec := range specs {
		ok, err := satisfies(raw, spec)
		if err != nil || !ok {
			return ok, err
		}
	}
	return true, nil
}

// highest returns the greatest non-prerelease version satisfying all specs.
func highest(versions []string, specs []string) (string, error) {
	best := ""
	var bestV version
	for _, raw := range versions {
		v, err := parseVersion(raw)
		if err != nil || v.pre != "" {
			continue
		}
		ok := true
		for _, spec := range specs {
			match, err := satisfiesVersion(v, spec)
			if err != nil {
				return "", err
			}
			if !match {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		if best == "" || compareRelease(v, bestV) > 0 {
			best = raw
			bestV = v
		}
	}
	if best == "" {
		return "", fmt.Errorf("no version satisfies %s", strings.Join(specs, " "))
	}
	return best, nil
}
