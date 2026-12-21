package lib

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/BurntSushi/toml"
)

// Config represents the supported subset of mdBook's book.toml.
type Config struct {
	Book   BookConfig   `toml:"book"`
	Build  BuildConfig  `toml:"build"`
	Output OutputConfig `toml:"output"`
}

// BookConfig holds [book] settings from book.toml.
type BookConfig struct {
	Title       string   `toml:"title"`
	Authors     []string `toml:"authors"`
	Description string   `toml:"description"`
	Src         string   `toml:"src"`
	Language    string   `toml:"language"`
}

// BuildConfig holds [build] settings from book.toml.
type BuildConfig struct {
	BuildDir string `toml:"build-dir"`
}

// OutputConfig holds [output] tables from book.toml.
type OutputConfig struct {
	HTML HTMLOutputConfig `toml:"html"`
}

// HTMLOutputConfig holds [output.html] settings from book.toml.
type HTMLOutputConfig struct {
	SiteURL          string   `toml:"site-url"`
	AdditionalCSS    []string `toml:"additional-css"`
	AdditionalJS     []string `toml:"additional-js"`
	GitRepositoryURL string   `toml:"git-repository-url"`
}

// DefaultConfig returns sensible defaults matching mdBook when book.toml is absent.
func DefaultConfig() Config {
	return Config{
		Book: BookConfig{
			Title:    "Book",
			Src:      "src",
			Language: "en",
		},
		Build: BuildConfig{
			BuildDir: "book",
		},
		Output: OutputConfig{
			HTML: HTMLOutputConfig{
				SiteURL: "/",
			},
		},
	}
}

// ParseConfig parses book.toml bytes and validates relative source/build paths.
func ParseConfig(data []byte) (Config, error) {
	cfg := DefaultConfig()
	if len(strings.TrimSpace(string(data))) == 0 {
		return cfg, nil
	}
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse book.toml: %w", err)
	}
	src, err := cleanRelativePath(cfg.Book.Src, "src")
	if err != nil {
		return Config{}, fmt.Errorf("book.src: %w", err)
	}
	cfg.Book.Src = src
	if strings.TrimSpace(cfg.Book.Language) == "" {
		cfg.Book.Language = "en"
	}
	if strings.TrimSpace(cfg.Book.Title) == "" {
		cfg.Book.Title = "Book"
	}
	buildDir, err := cleanRelativePath(cfg.Build.BuildDir, "book")
	if err != nil {
		return Config{}, fmt.Errorf("build.build-dir: %w", err)
	}
	cfg.Build.BuildDir = buildDir
	for i, p := range cfg.Output.HTML.AdditionalCSS {
		cleaned, err := cleanRelativePath(p, "")
		if err != nil || cleaned == "" {
			return Config{}, fmt.Errorf("output.html.additional-css[%d]: invalid path %q", i, p)
		}
		cfg.Output.HTML.AdditionalCSS[i] = cleaned
	}
	for i, p := range cfg.Output.HTML.AdditionalJS {
		cleaned, err := cleanRelativePath(p, "")
		if err != nil || cleaned == "" {
			return Config{}, fmt.Errorf("output.html.additional-js[%d]: invalid path %q", i, p)
		}
		cfg.Output.HTML.AdditionalJS[i] = cleaned
	}
	return cfg, nil
}

// cleanRelativePath normalizes a POSIX relative path and rejects absolute paths or parent escapes.
func cleanRelativePath(raw, fallback string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fallback, nil
	}
	if strings.ContainsRune(trimmed, '\\') || strings.HasPrefix(trimmed, "/") {
		return "", errors.New("path must be relative and stay inside the book root")
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == ".." {
			return "", errors.New("path cannot contain '..'")
		}
	}
	cleaned := path.Clean(trimmed)
	if cleaned == "." || cleaned == "" {
		return fallback, nil
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", errors.New("path must stay inside the book root")
	}
	return cleaned, nil
}
