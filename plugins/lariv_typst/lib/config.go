package lib

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	configNamespace    = "lariv_typst"
	maxFontBytes       = 50 << 20
	fontFetchWait      = 30 * time.Second
	googleFontsRawBase = "https://raw.githubusercontent.com/google/fonts/master"
)

var metadataFilenameRe = regexp.MustCompile(`(?m)^\s*filename:\s*("(?:\\.|[^"\\])*")\s*$`)

// Config holds the [lariv_typst] section from config.toml.
type Config struct {
	// Fonts lists extra font sources: local paths (with or without file://),
	// HTTP(S) URLs, or googlefontsgit://<license>/<fontname> specifications.
	Fonts []string `toml:"fonts"`
}

// LoadConfiguredFonts reads or downloads font files from local paths, HTTP(S) URLs,
// or googlefontsgit://<license>/<fontname> sources into an asset index keyed under
// "fonts/<name>". Duplicate filenames are disambiguated with an 8-hex-char SHA-256 prefix.
// Each source is capped at 50 MiB with a 30s HTTP timeout.
func LoadConfiguredFonts(ctx context.Context, sources []string) (assetIndex, error) {
	return loadConfiguredFonts(ctx, sources, googleFontsRawBase)
}

func loadConfiguredFonts(ctx context.Context, sources []string, gfBase string) (assetIndex, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	out := assetIndex{}
	client := &http.Client{Timeout: fontFetchWait}
	addFont := func(data []byte, name string) {
		sum := sha256.Sum256(data)
		ver := hex.EncodeToString(sum[:])
		key := fontsPrefix + name
		if _, exists := out[key]; exists {
			key = fontsPrefix + ver[:8] + "-" + name
		}
		out[key] = asset{
			data:        data,
			contentType: contentTypeFor(name),
			version:     ver,
		}
	}

	for _, raw := range sources {
		src := strings.TrimSpace(raw)
		if src == "" {
			continue
		}
		if gfPath, ok := parseGoogleFontsGitSource(src); ok {
			if err := loadGoogleFontsGit(ctx, client, gfBase, gfPath, addFont); err != nil {
				return nil, fmt.Errorf("lariv_typst font %q: %w", src, err)
			}
			continue
		}
		data, name, err := fetchFontSource(ctx, client, src)
		if err != nil {
			return nil, fmt.Errorf("lariv_typst font %q: %w", src, err)
		}
		if len(data) == 0 {
			return nil, fmt.Errorf("lariv_typst font %q: file is empty", src)
		}
		addFont(data, name)
	}
	return out, nil
}

func parseGoogleFontsGitSource(src string) (string, bool) {
	var rest string
	switch {
	case strings.HasPrefix(src, "googlefontsgit://"):
		rest = strings.TrimPrefix(src, "googlefontsgit://")
	case strings.HasPrefix(src, "googlefontsgit:"):
		rest = strings.TrimPrefix(src, "googlefontsgit:")
	default:
		return "", false
	}
	rest = strings.Trim(rest, "/")
	return rest, true
}

func loadGoogleFontsGit(ctx context.Context, client *http.Client, baseURL, fontPath string, addFont func([]byte, string)) error {
	parts := strings.Split(fontPath, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || parts[0] == ".." || parts[1] == ".." {
		return fmt.Errorf("invalid googlefontsgit path %q: expected <license>/<fontname>", fontPath)
	}
	dirURL := strings.TrimRight(baseURL, "/") + "/" + parts[0] + "/" + parts[1]
	metaBytes, err := httpGetBytes(ctx, client, dirURL+"/METADATA.pb")
	if err != nil {
		return fmt.Errorf("fetch METADATA.pb: %w", err)
	}
	filenames := parseGoogleFontsMetadata(metaBytes)
	if len(filenames) == 0 {
		return fmt.Errorf("no font files found in %s/METADATA.pb", dirURL)
	}
	for _, filename := range filenames {
		fontURL := dirURL + "/" + filename
		data, err := httpGetBytes(ctx, client, fontURL)
		if err != nil {
			return fmt.Errorf("download %s: %w", filename, err)
		}
		if len(data) == 0 {
			return fmt.Errorf("%s: file is empty", filename)
		}
		addFont(data, path.Base(filename))
	}
	return nil
}

func parseGoogleFontsMetadata(raw []byte) []string {
	matches := metadataFilenameRe.FindAllSubmatch(raw, -1)
	seen := make(map[string]bool, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		name, err := strconv.Unquote(string(m[1]))
		if err != nil {
			continue
		}
		name = strings.TrimSpace(name)
		switch strings.ToLower(path.Ext(name)) {
		case ".ttf", ".otf", ".ttc", ".otc":
		default:
			continue
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

func httpGetBytes(ctx context.Context, client *http.Client, target string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFontBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFontBytes {
		return nil, fmt.Errorf("exceeds %d bytes", maxFontBytes)
	}
	return data, nil
}

func fetchFontSource(ctx context.Context, client *http.Client, src string) ([]byte, string, error) {
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		data, err := httpGetBytes(ctx, client, src)
		if err != nil {
			return nil, "", err
		}
		return data, fontNameFromURL(src), nil
	}

	if after, ok := strings.CutPrefix(src, "file://"); ok {
		src = after
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return nil, "", err
	}
	if len(data) > maxFontBytes {
		return nil, "", fmt.Errorf("exceeds %d bytes", maxFontBytes)
	}
	name := sanitizeFontName(filepath.Base(src))
	if name == "" {
		name = "font.ttf"
	}
	return data, name, nil
}

func fontNameFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err == nil {
		if base := sanitizeFontName(path.Base(u.Path)); base != "" {
			return base
		}
	}
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:8]) + ".ttf"
}

func sanitizeFontName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || name == "/" {
		return ""
	}
	return name
}
