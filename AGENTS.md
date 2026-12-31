# Agent Instructions

## Theming & Colors (CRITICAL)

**Hardcoded colors are strictly forbidden in Lariv components, templates, inline Go HTML, and component CSS.** Treat any hardcoded color literal as a bug.

### Rules
1. **Never hardcode colors:** Do NOT write `#hex`, `rgb()`, `rgba()`, `hsl()`, `hsla()`, `oklch()`, raw `oklab()`, or named CSS colors (`white`, `black`, `red`, `gray`, etc.) in web components, `.templ` fragments, Go HTML formatters, or plugin stylesheets.
2. **Never use `:host-context([data-theme="dark"])`:** Firefox and Safari do not support `:host-context()`. All theme-dependent colors must come from `--lariv-*` CSS custom properties, which inherit cleanly through Shadow DOM.
3. **Use the config-backed OKLab priority system:**
   - The server validates and sends only the 4 base scale configs (`color`, `danger`, `success`, `selection`) from `[web_components]` in `config.toml` via `<script type="application/json" data-lariv-config>`.
   - `plugins/web_components/lib/js/lariv-theme.js` computes every priority color client-side:
     - **Light theme:** starts at `lightColor` (`p = 0`) and interpolates toward `accentColor` in `lightPriorityIncrement` percent steps (clamped to `100%`).
     - **Dark theme:** starts at `darkColor` (`p = 0`) and interpolates toward `accentColor` in `darkPriorityIncrement` percent steps (clamped to `100%`).
   - Use CSS custom properties `--lariv-<role>-<p>` (where `<role>` is `color`, `danger`, `success`, or `selection` and `<p>` is a whole number `>= 0`).
   - For JS-driven rendering (SVG data URIs, Canvas, MapLibre layers, default `<input type="color">` value), import `priorityColor`, `priorityTextColor`, `priorityHex`, or `ensurePriorityVar` from `./lariv-theme.js`.
4. **Text color is strictly black or white:**
   - Text color is **not** configurable. Always pair a background `--lariv-<role>-<p>` with its matching `--lariv-<role>-<p>-text` (automatically computed as `#000000` or `#ffffff` by WCAG relative luminance contrast), or `inherit` from its surrounding themed surface.
   - Express text hierarchy and emphasis using **typography** (`font-size`, `font-weight`, `font-style: italic`, `text-decoration: underline` / `line-through`) instead of gray, purple, red, or green text.
5. **Narrow Allowed Exceptions:**
   - `lariv-theme.js` (the theme engine itself, holding default OKLab endpoints and `#000000`/`#ffffff` contrast outputs).
   - `lariv-field-color.js` (renders user-provided data color swatches).
   - Minified third-party vendor bundles (`lariv-calendarjs.js`, `bwip-js-min.js`, `qrcode.min.js`).
   - Standalone published-site / static-doc templates outside the admin app shell (`plugins/lariv_grapejs/lib/assets/*.css`, `plugins/lariv_mdbook/lib/assets/book.css`).
6. **Verify before finishing:** Run `go test ./plugins/web_components/...` (includes `TestNoHardcodedColorsInCoreWebComponents`) and `node --test plugins/web_components/lib/lariv-theme.test.mjs`.
