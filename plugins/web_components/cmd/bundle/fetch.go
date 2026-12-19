package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const maxPackageBytes = 32 << 20

var packageName = regexp.MustCompile(`^(?:@[a-z0-9][a-z0-9._-]*/)?[a-z0-9][a-z0-9._-]*$`)

var exactVersion = regexp.MustCompile(`^(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)$`)

type packageFile struct {
	Dependencies map[string]string `json:"dependencies"`
	Overrides    map[string]string `json:"overrides"`
}

type lockFile struct {
	Packages map[string]lockPkg `json:"packages"`
}

type lockPkg struct {
	Version      string            `json:"version"`
	Tarball      string            `json:"tarball"`
	Integrity    string            `json:"integrity"`
	Dependencies map[string]string `json:"dependencies,omitempty"`
}

type versionDoc struct {
	Version      string            `json:"version"`
	Dependencies map[string]string `json:"dependencies"`
	Dist         struct {
		Tarball   string `json:"tarball"`
		Integrity string `json:"integrity"`
	} `json:"dist"`
}

func readDirect(path string) (map[string]string, map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var file packageFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if len(file.Dependencies) == 0 {
		return nil, nil, fmt.Errorf("%s has no dependencies", path)
	}
	for name, version := range file.Dependencies {
		if !validPackageName(name) {
			return nil, nil, fmt.Errorf("invalid package name %q", name)
		}
		if !exactVersion.MatchString(version) {
			return nil, nil, fmt.Errorf("%s: %s must be an exact version, got %q", path, name, version)
		}
	}
	for name, version := range file.Overrides {
		if !validPackageName(name) {
			return nil, nil, fmt.Errorf("invalid override package name %q", name)
		}
		if !exactVersion.MatchString(version) {
			return nil, nil, fmt.Errorf("%s: override %s must be an exact version, got %q", path, name, version)
		}
	}
	return file.Dependencies, file.Overrides, nil
}

func readLock(path string) (*lockFile, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return &lockFile{Packages: map[string]lockPkg{}}, nil
	}
	if err != nil {
		return nil, err
	}
	var file lockFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if file.Packages == nil {
		file.Packages = map[string]lockPkg{}
	}
	return &file, nil
}

// resolveClosure performs fixed-point BFS over direct and transitive dependencies,
// applying overrides and reusing lockfile entries whenever they satisfy all specs.
func resolveClosure(direct, overrides map[string]string, lock *lockFile, client *http.Client) (map[string]lockPkg, error) {
	chosen := map[string]lockPkg{}
	for {
		required := map[string][]string{}
		type edge struct {
			name string
			spec string
		}
		queue := make([]edge, 0, len(direct))
		names := sortedKeys(direct)
		for _, name := range names {
			spec := direct[name]
			if ov, ok := overrides[name]; ok {
				spec = ov
			}
			queue = append(queue, edge{name, spec})
		}
		seen := map[string]struct{}{}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			key := cur.name + "\x00" + cur.spec
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			required[cur.name] = appendUnique(required[cur.name], cur.spec)
			pkg, ok := chosen[cur.name]
			if !ok {
				continue
			}
			depNames := sortedKeys(pkg.Dependencies)
			for _, dep := range depNames {
				spec := pkg.Dependencies[dep]
				if ov, ok := overrides[dep]; ok {
					spec = ov
				}
				queue = append(queue, edge{dep, spec})
			}
		}

		changed := false
		reqNames := make([]string, 0, len(required))
		for name := range required {
			reqNames = append(reqNames, name)
		}
		sort.Strings(reqNames)
		for _, name := range reqNames {
			specs := required[name]
			if pkg, ok := chosen[name]; ok {
				match, err := satisfiesAll(pkg.Version, specs)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", name, err)
				}
				if match {
					continue
				}
			}
			next, err := choosePackage(name, specs, lock, client)
			if err != nil {
				return nil, err
			}
			if prev, ok := chosen[name]; !ok || prev.Version != next.Version {
				changed = true
			}
			chosen[name] = next
		}
		for name := range chosen {
			if _, ok := required[name]; ok {
				continue
			}
			delete(chosen, name)
			changed = true
		}
		if !changed {
			return chosen, nil
		}
	}
}

func choosePackage(name string, specs []string, lock *lockFile, client *http.Client) (lockPkg, error) {
	if !validPackageName(name) {
		return lockPkg{}, fmt.Errorf("invalid package name %q", name)
	}
	if pkg, ok := lock.Packages[name]; ok {
		match, err := satisfiesAll(pkg.Version, specs)
		if err != nil {
			return lockPkg{}, fmt.Errorf("%s: %w", name, err)
		}
		if match {
			return pkg, nil
		}
	}
	version := ""
	if len(specs) == 1 && exactVersion.MatchString(specs[0]) {
		version = specs[0]
	} else {
		listed, err := listVersions(client, name)
		if err != nil {
			return lockPkg{}, err
		}
		version, err = highest(listed, specs)
		if err != nil {
			return lockPkg{}, fmt.Errorf("%s: %w", name, err)
		}
	}
	doc, err := fetchVersion(client, name, version)
	if err != nil {
		return lockPkg{}, err
	}
	if doc.Dist.Tarball == "" || doc.Dist.Integrity == "" {
		return lockPkg{}, fmt.Errorf("%s@%s: registry document is missing the tarball", name, version)
	}
	deps := doc.Dependencies
	if len(deps) == 0 {
		deps = nil
	}
	return lockPkg{
		Version:      doc.Version,
		Tarball:      doc.Dist.Tarball,
		Integrity:    doc.Dist.Integrity,
		Dependencies: deps,
	}, nil
}

func listVersions(client *http.Client, name string) ([]string, error) {
	body, err := get(client, registryURL(name, ""), "application/vnd.npm.install-v1+json")
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", name, err)
	}
	var doc struct {
		Versions map[string]json.RawMessage `json:"versions"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("list %s: %w", name, err)
	}
	out := make([]string, 0, len(doc.Versions))
	for version := range doc.Versions {
		out = append(out, version)
	}
	return out, nil
}

func fetchVersion(client *http.Client, name, version string) (versionDoc, error) {
	body, err := get(client, registryURL(name, version), "")
	if err != nil {
		return versionDoc{}, fmt.Errorf("fetch %s@%s: %w", name, version, err)
	}
	var doc versionDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return versionDoc{}, fmt.Errorf("fetch %s@%s: %w", name, version, err)
	}
	if doc.Version == "" {
		doc.Version = version
	}
	return doc, nil
}

func registryURL(name, version string) string {
	u := "https://registry.npmjs.org/" + url.PathEscape(name)
	if version != "" {
		u += "/" + url.PathEscape(version)
	}
	return u
}

func get(client *http.Client, rawURL, accept string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "lariv-web-components-bundle")
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxPackageBytes+1))
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", rawURL, res.Status)
	}
	if len(body) > maxPackageBytes {
		return nil, fmt.Errorf("%s: response exceeds %d bytes", rawURL, maxPackageBytes)
	}
	return body, nil
}

func writeLock(path string, packages map[string]lockPkg) error {
	data, err := json.MarshalIndent(lockFile{Packages: packages}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	old, err := os.ReadFile(path)
	if err == nil && bytes.Equal(old, data) {
		return nil
	}
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func install(root string, packages map[string]lockPkg, client *http.Client) error {
	vendor := filepath.Join(root, "web", "vendor", "node_modules")
	if err := os.MkdirAll(vendor, 0o755); err != nil {
		return err
	}
	if err := pruneVendor(vendor, packages); err != nil {
		return err
	}
	names := make([]string, 0, len(packages))
	for name := range packages {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := installOne(vendor, name, packages[name], client); err != nil {
			return err
		}
	}
	return nil
}

func pruneVendor(vendor string, packages map[string]lockPkg) error {
	entries, err := os.ReadDir(vendor)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, "@") {
			scope := filepath.Join(vendor, name)
			kids, err := os.ReadDir(scope)
			if err != nil {
				return err
			}
			for _, kid := range kids {
				full := name + "/" + kid.Name()
				if _, ok := packages[full]; ok {
					continue
				}
				if err := os.RemoveAll(filepath.Join(scope, kid.Name())); err != nil {
					return err
				}
			}
			left, err := os.ReadDir(scope)
			if err != nil {
				return err
			}
			if len(left) == 0 {
				if err := os.Remove(scope); err != nil {
					return err
				}
			}
			continue
		}
		if _, ok := packages[name]; ok {
			continue
		}
		if err := os.RemoveAll(filepath.Join(vendor, name)); err != nil {
			return err
		}
	}
	return nil
}

func installOne(vendor, name string, pkg lockPkg, client *http.Client) error {
	dir := filepath.Join(vendor, filepath.FromSlash(name))
	if installed, ok := installedVersion(dir); ok && installed == pkg.Version {
		return nil
	}
	fmt.Fprintf(os.Stderr, "vendor %s@%s\n", name, pkg.Version)
	body, err := get(client, pkg.Tarball, "")
	if err != nil {
		return fmt.Errorf("download %s@%s: %w", name, pkg.Version, err)
	}
	if err := verifyIntegrity(pkg.Integrity, body); err != nil {
		return fmt.Errorf("%s@%s: %w", name, pkg.Version, err)
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := untarPackage(body, dir); err != nil {
		return fmt.Errorf("unpack %s@%s: %w", name, pkg.Version, err)
	}
	return nil
}

func installedVersion(dir string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return "", false
	}
	var meta struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &meta); err != nil || meta.Version == "" {
		return "", false
	}
	return meta.Version, true
}

// verifyIntegrity requires at least one sha512- SRI token in integrity to match data.
func verifyIntegrity(integrity string, data []byte) error {
	for _, part := range strings.Fields(integrity) {
		encoded, ok := strings.CutPrefix(part, "sha512-")
		if !ok {
			continue
		}
		want, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return fmt.Errorf("integrity: %w", err)
		}
		sum := sha512.Sum512(data)
		if !bytes.Equal(want, sum[:]) {
			return fmt.Errorf("integrity mismatch")
		}
		return nil
	}
	return fmt.Errorf("missing sha512 integrity")
}

// untarPackage strips the single top-level directory npm tarballs wrap files in,
// rejects path-traversal entries, and permits only regular files and directories.
func untarPackage(data []byte, dest string) error {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		cleaned := path.Clean(hdr.Name)
		if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || path.IsAbs(cleaned) {
			return fmt.Errorf("unsafe tarball path %q", hdr.Name)
		}
		_, rel, hasSlash := strings.Cut(cleaned, "/")
		if !hasSlash || rel == "" || rel == "." {
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(rel))
		relTo, err := filepath.Rel(dest, target)
		if err != nil || relTo == ".." || strings.HasPrefix(relTo, ".."+string(filepath.Separator)) {
			return fmt.Errorf("unsafe tarball path %q", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
			if err != nil {
				return err
			}
			if _, err := io.Copy(f, io.LimitReader(tr, maxPackageBytes)); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unsupported tarball entry %q", hdr.Name)
		}
	}
}

func validPackageName(name string) bool {
	if strings.Contains(name, "..") || strings.Contains(name, "\\") {
		return false
	}
	return packageName.MatchString(name)
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for key := range m {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func appendUnique(items []string, item string) []string {
	for _, existing := range items {
		if existing == item {
			return items
		}
	}
	return append(items, item)
}

func httpClient() *http.Client {
	return &http.Client{Timeout: 60 * time.Second}
}
