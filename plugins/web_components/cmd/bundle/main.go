// Command bundle vendors npm packages, fetches SHA-256-pinned assets, copies
// vendored files (optionally brotli-compressed), and bundles ES module entries
// with esbuild for Lariv web-component plugins.
//
// Flags:
//
//	-root string  plugin directory that contains web/ (required)
//	-entry value  esbuild entry as web/src/<name>.js=lib/js/<out>.js (repeatable)
//	-copy value   vendored file as <path under web/vendor/node_modules>=<plugin path> (repeatable)
//	-shared       externalize shared CodeMirror/Lezer packages to ./lariv-input-code-textarea.js
//	-brotli       write every -copy output brotli-compressed at maximum quality (LGWin 24)
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/andybalholm/brotli"
	"github.com/evanw/esbuild/pkg/api"
)

// relativeImport matches the component handler's rewrite of same-directory imports.
var relativeImport = regexp.MustCompile(`\./[a-z0-9-]+\.js`)

// multiFlag collects a repeatable flag.
type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }

func (m *multiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "bundle: %v\n", err)
		os.Exit(1)
	}
}

// run resolves and vendors the npm packages in web/packages.json, fetches the
// pinned assets in web/assets.json, copies vendored files, and bundles entries.
//
// Paths in -entry and -copy are relative to the plugin root. -root is relative
// to the directory this tool runs in, which go:generate changes to cmd/bundle.
func run() error {
	var entries, copies multiFlag
	rootFlag := flag.String("root", "", "plugin directory that contains web/ (required)")
	flag.Var(&entries, "entry", "esbuild entry as web/src/<name>.js=lib/js/<out>.js (repeatable)")
	flag.Var(&copies, "copy", "vendored file as <path under web/vendor/node_modules>=<plugin path> (repeatable)")
	shared := flag.Bool("shared", false, "bundle every -entry against the editor module "+sharedModule+" instead of inlining CodeMirror")
	brotliCopies := flag.Bool("brotli", false, "write every -copy output brotli-compressed at maximum quality")
	flag.Parse()

	if *rootFlag == "" {
		return fmt.Errorf("-root is required")
	}
	root, err := filepath.Abs(*rootFlag)
	if err != nil {
		return err
	}

	client := httpClient()
	direct, overrides, err := readDirect(filepath.Join(root, "web", "packages.json"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if len(direct) > 0 {
		lockPath := filepath.Join(root, "web", "pkg.lock")
		lock, err := readLock(lockPath)
		if err != nil {
			return err
		}
		chosen, err := resolveClosure(direct, overrides, lock, client)
		if err != nil {
			return err
		}
		if err := writeLock(lockPath, chosen); err != nil {
			return err
		}
		if err := install(root, chosen, client); err != nil {
			return err
		}
	}
	if err := fetchAssets(root, client); err != nil {
		return err
	}
	for _, c := range copies {
		if err := copyVendored(root, c, *brotliCopies); err != nil {
			return err
		}
	}
	for _, e := range entries {
		if err := bundleEntry(root, e, *shared); err != nil {
			return err
		}
	}
	return nil
}

// sharedModule is the editor bundle that owns the single copy of CodeMirror and Lezer.
// Entries built with -shared import these packages from it instead of inlining them.
const sharedModule = "./lariv-input-code-textarea.js"

// sharedPackage matches the packages the editor bundle exports. Packages that only a
// language uses, such as @codemirror/lang-html, stay inside that language's bundle.
var sharedPackage = regexp.MustCompile(`^@(codemirror/(autocomplete|commands|language|lint|state|view)|lezer/(common|highlight|lr))$`)

// sharedPlugin resolves shared packages to sharedModule as an external import.
func sharedPlugin() api.Plugin {
	return api.Plugin{
		Name: "lariv-shared",
		Setup: func(build api.PluginBuild) {
			build.OnResolve(api.OnResolveOptions{Filter: `^@(codemirror|lezer)/`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
				if !sharedPackage.MatchString(args.Path) {
					return api.OnResolveResult{}, nil
				}
				return api.OnResolveResult{Path: sharedModule, External: true}, nil
			})
		},
	}
}

// bundleEntry builds one "src=out" pair with esbuild. With shared set, CodeMirror and
// Lezer imports resolve to sharedModule rather than being bundled.
func bundleEntry(root, spec string, shared bool) error {
	src, out, err := splitPair("entry", spec)
	if err != nil {
		return err
	}
	src, err = cleanRel(src)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(src, "web/src/") {
		return fmt.Errorf("entry %q must be under web/src/", src)
	}
	out, err = cleanRel(out)
	if err != nil {
		return err
	}
	outPath, err := pluginPath(root, out)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}

	options := api.BuildOptions{
		AbsWorkingDir:     root,
		EntryPoints:       []string{src},
		Outfile:           out,
		Bundle:            true,
		Write:             true,
		Format:            api.FormatESModule,
		Platform:          api.PlatformBrowser,
		Target:            api.ES2022,
		MinifyWhitespace:  true,
		MinifyIdentifiers: true,
		MinifySyntax:      true,
		TreeShaking:       api.TreeShakingTrue,
		Drop:              api.DropConsole | api.DropDebugger,
		LegalComments:     api.LegalCommentsNone,
		NodePaths:         []string{filepath.Join(root, "web", "vendor", "node_modules")},
		Loader: map[string]api.Loader{
			".woff2": api.LoaderDataURL,
			".woff":  api.LoaderEmpty,
			".ttf":   api.LoaderEmpty,
		},
		Banner: map[string]string{
			"js": "/* Code generated by cmd/bundle. DO NOT EDIT. */",
		},
		LogLevel: api.LogLevelSilent,
	}
	if shared {
		options.External = []string{sharedModule}
		options.Plugins = []api.Plugin{sharedPlugin()}
	}
	result := api.Build(options)
	if len(result.Errors) > 0 {
		for _, msg := range result.Errors {
			loc := ""
			if msg.Location != nil {
				loc = fmt.Sprintf("%s:%d:%d: ", msg.Location.File, msg.Location.Line, msg.Location.Column)
			}
			fmt.Fprintf(os.Stderr, "esbuild error: %s%s\n", loc, msg.Text)
		}
		return fmt.Errorf("esbuild failed for %s", src)
	}
	for _, msg := range result.Warnings {
		fmt.Fprintf(os.Stderr, "esbuild warning: %s\n", msg.Text)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		return err
	}
	for _, m := range relativeImport.FindAll(data, -1) {
		if shared && string(m) == sharedModule {
			continue
		}
		return fmt.Errorf("bundle contains relative import %q which the component handler would rewrite", m)
	}
	if strings.HasSuffix(outPath, ".br") {
		compressed, err := compressBrotli(data)
		if err != nil {
			return fmt.Errorf("brotli %s: %w", out, err)
		}
		return os.WriteFile(outPath, compressed, 0o644)
	}
	return nil
}

func compressBrotli(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	w := brotli.NewWriterOptions(&buf, brotli.WriterOptions{Quality: brotli.BestCompression, LGWin: 24})
	if _, err := w.Write(data); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// copyVendored copies one file from web/vendor/node_modules into the plugin.
// It is used for binaries such as WASM that esbuild does not bundle. With compress set,
// the output is brotli-compressed at maximum quality with the largest window.
func copyVendored(root, spec string, compress bool) error {
	src, dst, err := splitPair("copy", spec)
	if err != nil {
		return err
	}
	srcRel, err := cleanRel(src)
	if err != nil {
		return err
	}
	srcPath := filepath.Join(root, "web", "vendor", "node_modules", filepath.FromSlash(srcRel))
	dstPath, err := pluginPath(root, dst)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return fmt.Errorf("copy %s: %w", src, err)
	}
	compress = compress || strings.HasSuffix(dstPath, ".br")
	if existing, err := os.ReadFile(dstPath); err == nil {
		if compress {
			if dec, err := io.ReadAll(brotli.NewReader(bytes.NewReader(existing))); err == nil && bytes.Equal(dec, data) {
				return nil
			}
		} else if bytes.Equal(existing, data) {
			return nil
		}
	}
	if compress {
		var err error
		data, err = compressBrotli(data)
		if err != nil {
			return fmt.Errorf("brotli %s: %w", src, err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dstPath, data, 0o644)
}

func splitPair(kind, spec string) (string, string, error) {
	left, right, ok := strings.Cut(spec, "=")
	if !ok || left == "" || right == "" {
		return "", "", fmt.Errorf("-%s %q: want <from>=<to>", kind, spec)
	}
	return left, right, nil
}

// cleanRel validates a slash-separated path relative to a root and returns its
// cleaned form. It rejects absolute paths and anything that escapes the root.
func cleanRel(rel string) (string, error) {
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel)))
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("path %q escapes the plugin root", rel)
	}
	return clean, nil
}

// pluginPath resolves rel under root after validating it.
func pluginPath(root, rel string) (string, error) {
	clean, err := cleanRel(rel)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, filepath.FromSlash(clean)), nil
}
