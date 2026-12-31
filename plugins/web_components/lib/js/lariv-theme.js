// Client-side OKLab priority-based theme engine for Lariv web components.
//
// The server sends only the 4 base scale configs (color, danger, success, selection)
// via <script type="application/json" data-lariv-config>. This module interpolates
// every priority color client-side in OKLab space and chooses strictly black or white
// text for each background color by WCAG relative luminance contrast.
//
// Components read --lariv-<role>-<p> and --lariv-<role>-<p>-text custom properties
// (which inherit through Shadow DOM) without :host-context([data-theme="dark"]).

const STYLE_ID = "lariv-theme-vars";
const DYNAMIC_STYLE_ID = "lariv-theme-dynamic-vars";
const ROLES = ["color", "danger", "success", "selection"];
const TEXTURE_SURFACES = ["background", "tables", "left-sidebar", "right-sidebar", "topbar"];
const TEXTURE_PRESETS = ["none", "paper", "noise", "linen", "dots", "grid", "ruled", "custom"];
const MIN_PREGENERATED_MAX_PRIORITY = 20;
const MAX_PREGENERATED_PRIORITY = 100;

export const DEFAULT_TEXTURE_CONFIG = {
  preset: "none",
  opacity: 0.12,
  scale: 1,
  blendMode: "",
  frequency: 0.65,
  octaves: 4,
  tileSize: 256,
  seed: 1,
  surfaces: ["background"],
  css: "",
};

export const DEFAULT_THEME_CONFIG = {
  color: {
    lightColor: "oklab(0.9950 0.0000 0.0000)",
    darkColor: "oklab(0.2533 -0.0048 -0.0152)",
    accentColor: "oklab(0.6200 -0.0030 -0.0100)",
    lightPriorityIncrement: 5,
    darkPriorityIncrement: 5,
  },
  danger: {
    lightColor: "oklab(0.9400 0.0300 0.0120)",
    darkColor: "oklab(0.2800 0.0950 0.0450)",
    accentColor: "oklab(0.6200 0.2200 0.1100)",
    lightPriorityIncrement: 5,
    darkPriorityIncrement: 5,
  },
  success: {
    lightColor: "oklab(0.9400 -0.0350 0.0200)",
    darkColor: "oklab(0.2700 -0.0750 0.0450)",
    accentColor: "oklab(0.6300 -0.1550 0.0950)",
    lightPriorityIncrement: 5,
    darkPriorityIncrement: 5,
  },
  selection: {
    lightColor: "oklab(0.9350 0.0050 -0.0400)",
    darkColor: "oklab(0.2600 0.0450 -0.1450)",
    accentColor: "oklab(0.5500 0.0850 -0.2200)",
    lightPriorityIncrement: 5,
    darkPriorityIncrement: 5,
  },
};

const BLACK = "#000000";
const WHITE = "#ffffff";

function clamp(v, min, max) {
  return v < min ? min : v > max ? max : v;
}

export function parseOKLab(raw) {
  const s = String(raw ?? "").trim();
  const match = s.match(/^oklab\(\s*([^\s/]+)\s+([^\s/]+)\s+([^\s/]+)\s*\)$/i);
  if (!match) {
    throw new Error(`Invalid OKLab color: ${raw}`);
  }
  const parseComp = (tok, isLightness) => {
    if (tok.endsWith("%")) {
      const n = Number(tok.slice(0, -1));
      if (!Number.isFinite(n)) throw new Error(`Invalid OKLab component: ${tok}`);
      return isLightness ? n / 100 : (n / 100) * 0.4;
    }
    const n = Number(tok);
    if (!Number.isFinite(n)) throw new Error(`Invalid OKLab component: ${tok}`);
    return n;
  };
  const L = parseComp(match[1], true);
  const a = parseComp(match[2], false);
  const b = parseComp(match[3], false);
  if (L < 0 || L > 1) {
    throw new Error(`OKLab lightness out of [0, 1] range: ${L}`);
  }
  return { L, a, b };
}

function srgbByteToLinear(byte) {
  const c = byte / 255;
  return c <= 0.04045 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4);
}

function linearSRGBToOKLab(r, g, b) {
  const l = 0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b;
  const m = 0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b;
  const s = 0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b;
  const l_ = Math.cbrt(l);
  const m_ = Math.cbrt(m);
  const s_ = Math.cbrt(s);
  return {
    L: 0.2104542553 * l_ + 0.7936177850 * m_ - 0.0040720468 * s_,
    a: 1.9779984951 * l_ - 2.4285922050 * m_ + 0.4505937099 * s_,
    b: 0.0259040371 * l_ + 0.7827717662 * m_ - 0.8086757660 * s_,
  };
}

let colorCanvasCtx = null;

function browserColorToOKLab(raw) {
  if (typeof document === "undefined") return null;
  if (typeof CSS !== "undefined" && typeof CSS.supports === "function" && !CSS.supports("color", raw)) {
    return null;
  }
  if (!colorCanvasCtx) {
    const canvas = document.createElement("canvas");
    canvas.width = 1;
    canvas.height = 1;
    colorCanvasCtx = canvas.getContext("2d", { willReadFrequently: true });
  }
  if (!colorCanvasCtx) return null;
  colorCanvasCtx.clearRect(0, 0, 1, 1);
  colorCanvasCtx.fillStyle = raw;
  colorCanvasCtx.fillRect(0, 0, 1, 1);
  const [r, g, b] = colorCanvasCtx.getImageData(0, 0, 1, 1).data;
  return linearSRGBToOKLab(srgbByteToLinear(r), srgbByteToLinear(g), srgbByteToLinear(b));
}

export function parseColor(raw) {
  const s = String(raw ?? "").trim();
  if (!s) throw new Error(`Invalid CSS color: ${raw}`);
  if (/^oklab\(/i.test(s)) {
    return parseOKLab(s);
  }
  const hex = s.match(/^#([0-9a-f]{3}|[0-9a-f]{6})$/i);
  if (hex) {
    let h = hex[1];
    if (h.length === 3) h = h[0] + h[0] + h[1] + h[1] + h[2] + h[2];
    const r = srgbByteToLinear(parseInt(h.slice(0, 2), 16));
    const g = srgbByteToLinear(parseInt(h.slice(2, 4), 16));
    const b = srgbByteToLinear(parseInt(h.slice(4, 6), 16));
    return linearSRGBToOKLab(r, g, b);
  }
  const resolved = browserColorToOKLab(s);
  if (resolved) return resolved;
  throw new Error(`Invalid or unsupported CSS color: ${raw}`);
}

function safeParseColor(raw, fallbackRaw) {
  try {
    return parseColor(raw);
  } catch {
    return parseColor(fallbackRaw);
  }
}

export function formatOKLab(c) {
  const norm = (v) => (Math.abs(v) < 0.00005 ? 0 : v);
  return `oklab(${norm(c.L).toFixed(4)} ${norm(c.A ?? c.a).toFixed(4)} ${norm(c.B ?? c.b).toFixed(4)})`;
}

export function interpolateOKLab(from, to, percent) {
  const t = clamp(Number(percent) || 0, 0, 100) / 100;
  return {
    L: from.L + (to.L - from.L) * t,
    a: from.a + (to.a - from.a) * t,
    b: from.b + (to.b - from.b) * t,
  };
}

export function oklabToLinearSRGB(c) {
  const l_ = c.L + 0.3963377774 * c.a + 0.2158037573 * c.b;
  const m_ = c.L - 0.1055613458 * c.a - 0.0638541728 * c.b;
  const s_ = c.L - 0.0894841775 * c.a - 1.2914855480 * c.b;

  const l = l_ * l_ * l_;
  const m = m_ * m_ * m_;
  const s = s_ * s_ * s_;

  const r = 4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s;
  const g = -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s;
  const b = -0.0041960863 * l - 0.7034186147 * m + 1.7076147010 * s;

  return [clamp(r, 0, 1), clamp(g, 0, 1), clamp(b, 0, 1)];
}

function linearToSRGBByte(v) {
  const srgb = v <= 0.0031308 ? 12.92 * v : 1.055 * Math.pow(v, 1 / 2.4) - 0.055;
  return Math.round(clamp(srgb, 0, 1) * 255);
}

export function oklabToHex(c) {
  const [r, g, b] = oklabToLinearSRGB(c);
  const h = (n) => n.toString(16).padStart(2, "0");
  return `#${h(linearToSRGBByte(r))}${h(linearToSRGBByte(g))}${h(linearToSRGBByte(b))}`;
}

export function contrastTextColor(oklab) {
  const [r, g, b] = oklabToLinearSRGB(oklab);
  const lum = 0.2126 * r + 0.7152 * g + 0.0722 * b;
  const contrastWhite = 1.05 / (lum + 0.05);
  const contrastBlack = (lum + 0.05) / 0.05;
  return contrastBlack >= contrastWhite ? BLACK : WHITE;
}

function normalizeScale(raw, fallback) {
  const lightInc = Number(raw?.lightPriorityIncrement);
  const darkInc = Number(raw?.darkPriorityIncrement);
  return {
    lightColor: typeof raw?.lightColor === "string" && raw.lightColor.trim() ? raw.lightColor.trim() : fallback.lightColor,
    darkColor: typeof raw?.darkColor === "string" && raw.darkColor.trim() ? raw.darkColor.trim() : fallback.darkColor,
    accentColor: typeof raw?.accentColor === "string" && raw.accentColor.trim() ? raw.accentColor.trim() : fallback.accentColor,
    lightPriorityIncrement: Number.isFinite(lightInc) && lightInc > 0 && lightInc <= 100 ? lightInc : fallback.lightPriorityIncrement,
    darkPriorityIncrement: Number.isFinite(darkInc) && darkInc > 0 && darkInc <= 100 ? darkInc : fallback.darkPriorityIncrement,
  };
}

export function themeConfig() {
  let parsedTheme = null;
  if (typeof document !== "undefined") {
    const el = document.querySelector("script[data-lariv-config]");
    if (el) {
      try {
        const parsed = JSON.parse(el.textContent || "{}");
        if (parsed && typeof parsed.theme === "object" && parsed.theme !== null) {
          parsedTheme = parsed.theme;
        }
      } catch {}
    }
  }
  const base = normalizeScale(parsedTheme?.color, DEFAULT_THEME_CONFIG.color);
  return {
    color: base,
    danger: normalizeScale(parsedTheme?.danger, {
      ...DEFAULT_THEME_CONFIG.danger,
      lightPriorityIncrement: base.lightPriorityIncrement,
      darkPriorityIncrement: base.darkPriorityIncrement,
    }),
    success: normalizeScale(parsedTheme?.success, {
      ...DEFAULT_THEME_CONFIG.success,
      lightPriorityIncrement: base.lightPriorityIncrement,
      darkPriorityIncrement: base.darkPriorityIncrement,
    }),
    selection: normalizeScale(parsedTheme?.selection, {
      ...DEFAULT_THEME_CONFIG.selection,
      lightPriorityIncrement: base.lightPriorityIncrement,
      darkPriorityIncrement: base.darkPriorityIncrement,
    }),
  };
}

function assertPriority(priority) {
  if (!Number.isInteger(priority) || priority < 0) {
    throw new RangeError(`Theme priority must be a non-negative integer, got ${priority}`);
  }
}

function resolveScale(role, cfg) {
  const name = ROLES.includes(role) ? role : "color";
  return cfg[name];
}

function evaluateOKLab(priority, role = "color", theme = currentTheme(), cfg = themeConfig()) {
  assertPriority(priority);
  const scale = resolveScale(role, cfg);
  const fallback = DEFAULT_THEME_CONFIG[ROLES.includes(role) ? role : "color"];
  const start = theme === "dark"
    ? safeParseColor(scale.darkColor, fallback.darkColor)
    : safeParseColor(scale.lightColor, fallback.lightColor);
  const accent = safeParseColor(scale.accentColor, fallback.accentColor);
  const step = theme === "dark" ? scale.darkPriorityIncrement : scale.lightPriorityIncrement;
  return interpolateOKLab(start, accent, priority * step);
}

export function priorityColor(priority, role = "color", theme = currentTheme(), cfg = themeConfig()) {
  return formatOKLab(evaluateOKLab(priority, role, theme, cfg));
}

export function priorityTextColor(priority, role = "color", theme = currentTheme(), cfg = themeConfig()) {
  return contrastTextColor(evaluateOKLab(priority, role, theme, cfg));
}

export function priorityHex(priority, role = "color", theme = currentTheme(), cfg = themeConfig()) {
  return oklabToHex(evaluateOKLab(priority, role, theme, cfg));
}

export function maxPregeneratedPriority(cfg = themeConfig()) {
  let minInc = 100;
  for (const role of ROLES) {
    const s = cfg[role];
    if (s.lightPriorityIncrement > 0 && s.lightPriorityIncrement < minInc) minInc = s.lightPriorityIncrement;
    if (s.darkPriorityIncrement > 0 && s.darkPriorityIncrement < minInc) minInc = s.darkPriorityIncrement;
  }
  return Math.min(MAX_PREGENERATED_PRIORITY, Math.max(MIN_PREGENERATED_MAX_PRIORITY, Math.ceil(100 / minInc)));
}

export function textureConfig() {
  let raw = null;
  if (typeof document !== "undefined") {
    const el = document.querySelector("script[data-lariv-config]");
    if (el) {
      try {
        const parsed = JSON.parse(el.textContent || "{}");
        if (parsed && typeof parsed.texture === "object" && parsed.texture !== null) {
          raw = parsed.texture;
        }
      } catch {}
    }
  }
  const preset = typeof raw?.preset === "string" && TEXTURE_PRESETS.includes(raw.preset.toLowerCase())
    ? raw.preset.toLowerCase()
    : DEFAULT_TEXTURE_CONFIG.preset;
  const opacity = Number.isFinite(Number(raw?.opacity)) ? clamp(Number(raw.opacity), 0, 1) : DEFAULT_TEXTURE_CONFIG.opacity;
  const scale = Number.isFinite(Number(raw?.scale)) && Number(raw.scale) > 0 ? Number(raw.scale) : DEFAULT_TEXTURE_CONFIG.scale;
  const blendMode = typeof raw?.blendMode === "string" ? raw.blendMode.trim().toLowerCase() : "";
  const frequency = Number.isFinite(Number(raw?.frequency)) && Number(raw.frequency) > 0 ? Number(raw.frequency) : DEFAULT_TEXTURE_CONFIG.frequency;
  const octaves = Number.isInteger(Number(raw?.octaves)) && Number(raw.octaves) >= 1 && Number(raw.octaves) <= 5
    ? Number(raw.octaves)
    : DEFAULT_TEXTURE_CONFIG.octaves;
  const tileSize = Number.isFinite(Number(raw?.tileSize)) && Number(raw.tileSize) >= 16 && Number(raw.tileSize) <= 1024
    ? Math.round(Number(raw.tileSize))
    : DEFAULT_TEXTURE_CONFIG.tileSize;
  const seed = Number.isInteger(Number(raw?.seed)) ? Number(raw.seed) : DEFAULT_TEXTURE_CONFIG.seed;
  const surfaces = Array.isArray(raw?.surfaces) && raw.surfaces.length > 0
    ? raw.surfaces.map((s) => String(s).trim().toLowerCase()).filter(Boolean)
    : [...DEFAULT_TEXTURE_CONFIG.surfaces];
  const css = typeof raw?.css === "string" ? raw.css.trim() : "";
  return { preset, opacity, scale, blendMode, frequency, octaves, tileSize, seed, surfaces, css };
}

// Generates a mathematically toroidal (edge-wrapping) SVG noise tile.
// Setting filterUnits="userSpaceOnUse" with exact [0, 0, tileSize, tileSize] bounds
// ensures stitchTiles="stitch" wraps seamlessly across left<->right and top<->bottom.
// The color matrix strips chroma and replaces turbulence's noisy alpha with a uniform alpha.
function noiseDataURI({ frequency, octaves, tileSize, seed, opacity, mottle = false }) {
  const filters = [
    `<filter id="grain" x="0" y="0" width="${tileSize}" height="${tileSize}" filterUnits="userSpaceOnUse" color-interpolation-filters="sRGB">` +
      `<feTurbulence type="fractalNoise" baseFrequency="${frequency}" numOctaves="${octaves}" seed="${seed}" stitchTiles="stitch"/>` +
      `<feColorMatrix type="matrix" values="0.3333 0.3333 0.3333 0 0 0.3333 0.3333 0.3333 0 0 0.3333 0.3333 0.3333 0 0 0 0 0 0 ${opacity.toFixed(4)}"/>` +
    `</filter>`,
  ];
  const rects = [
    `<rect x="0" y="0" width="${tileSize}" height="${tileSize}" filter="url(#grain)"/>`,
  ];
  if (mottle) {
    const lowFreq = Math.max(0.01, Number((frequency * 0.06).toFixed(4)));
    const lowOpacity = (opacity * 0.65).toFixed(4);
    filters.push(
      `<filter id="mottle" x="0" y="0" width="${tileSize}" height="${tileSize}" filterUnits="userSpaceOnUse" color-interpolation-filters="sRGB">` +
        `<feTurbulence type="fractalNoise" baseFrequency="${lowFreq}" numOctaves="2" seed="${seed + 17}" stitchTiles="stitch"/>` +
        `<feColorMatrix type="matrix" values="0.3333 0.3333 0.3333 0 0 0.3333 0.3333 0.3333 0 0 0.3333 0.3333 0.3333 0 0 0 0 0 0 ${lowOpacity}"/>` +
      `</filter>`
    );
    rects.push(
      `<rect x="0" y="0" width="${tileSize}" height="${tileSize}" filter="url(#mottle)"/>`
    );
  }
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${tileSize}" height="${tileSize}" viewBox="0 0 ${tileSize} ${tileSize}"><defs>${filters.join("")}</defs>${rects.join("")}</svg>`;
  return `url("data:image/svg+xml,${encodeURIComponent(svg)}")`;
}

const SURFACE_PRIORITY = {
  background: 0,
  tables: 1,
  "left-sidebar": 2,
  "right-sidebar": 3,
  topbar: 4,
};

function surfaceInk(surface, theme, opacity, mult = 1, themeCfg = null) {
  const p = SURFACE_PRIORITY[surface] ?? 0;
  let isDarkText = theme !== "dark";
  if (themeCfg) {
    try {
      isDarkText = priorityTextColor(p, "color", theme, themeCfg) === BLACK;
    } catch {}
  }
  const a = clamp(opacity * mult, 0, 1).toFixed(3);
  return isDarkText ? `rgba(0, 0, 0, ${a})` : `rgba(255, 255, 255, ${a})`;
}

export function buildTextureLayer(texCfg = textureConfig(), theme = currentTheme(), surface = "background", themeCfg = null) {
  const preset = texCfg?.preset || "none";
  if (preset === "none") {
    return { image: "none", size: "auto", blend: "normal" };
  }
  const opacity = clamp(Number(texCfg.opacity ?? DEFAULT_TEXTURE_CONFIG.opacity), 0, 1);
  const scale = Number(texCfg.scale) > 0 ? Number(texCfg.scale) : 1;
  const frequency = Number(texCfg.frequency) > 0 ? Number(texCfg.frequency) : DEFAULT_TEXTURE_CONFIG.frequency;
  const octaves = Math.min(5, Math.max(1, Math.round(Number(texCfg.octaves) || DEFAULT_TEXTURE_CONFIG.octaves)));
  const tileSize = Math.min(1024, Math.max(16, Math.round(Number(texCfg.tileSize) || DEFAULT_TEXTURE_CONFIG.tileSize)));
  const seed = Number.isInteger(Number(texCfg.seed)) ? Number(texCfg.seed) : DEFAULT_TEXTURE_CONFIG.seed;
  const blend = texCfg.blendMode || (theme === "dark" ? "screen" : "multiply");

  const scaledTile = `${Math.round(tileSize * scale)}px ${Math.round(tileSize * scale)}px`;
  const tint = surfaceInk(surface, theme, opacity, 1, themeCfg);
  const softTint = surfaceInk(surface, theme, opacity, 0.55, themeCfg);

  switch (preset) {
    case "noise":
      return {
        image: noiseDataURI({ frequency, octaves, tileSize, seed, opacity, mottle: false }),
        size: scaledTile,
        blend,
      };
    case "paper":
      return {
        image: noiseDataURI({ frequency, octaves, tileSize, seed, opacity, mottle: true }),
        size: scaledTile,
        blend,
      };
    case "linen": {
      const a = Math.max(4, Math.round(8 * scale));
      const b = Math.max(4, Math.round(8 * scale));
      return {
        image: `linear-gradient(to bottom, ${tint} 1px, transparent 1px), linear-gradient(to right, ${softTint} 1px, transparent 1px)`,
        size: `${a}px ${b}px`,
        blend: `${blend}, ${blend}`,
      };
    }
    case "dots": {
      const step = Math.max(8, Math.round(20 * scale));
      const r = Math.max(1, Number((1.5 * scale).toFixed(2)));
      return {
        image: `radial-gradient(circle at 50% 50%, ${tint} ${r}px, transparent ${r + 0.5}px)`,
        size: `${step}px ${step}px`,
        blend,
      };
    }
    case "grid": {
      const step = Math.max(8, Math.round(24 * scale));
      return {
        image: `linear-gradient(to right, ${tint} 1px, transparent 1px), linear-gradient(to bottom, ${tint} 1px, transparent 1px)`,
        size: `${step}px ${step}px`,
        blend: `${blend}, ${blend}`,
      };
    }
    case "ruled": {
      const step = Math.max(12, Math.round(28 * scale));
      return {
        image: `linear-gradient(to bottom, transparent ${step - 1}px, ${tint} ${step - 1}px)`,
        size: `100% ${step}px`,
        blend,
      };
    }
    case "custom":
      return {
        image: texCfg.css || "none",
        size: texCfg.scale && texCfg.scale !== 1 ? scaledTile : "auto",
        blend,
      };
    default:
      return { image: "none", size: "auto", blend: "normal" };
  }
}

export function buildTextureCSS(texCfg = textureConfig(), theme = currentTheme(), themeCfg = null) {
  const enabled = new Set((texCfg?.surfaces || []).map((s) => String(s).toLowerCase()));
  const all = enabled.has("all");
  const lines = [];
  for (const surface of TEXTURE_SURFACES) {
    const layer = buildTextureLayer(texCfg, theme, surface, themeCfg);
    const active = layer.image !== "none" && (all || enabled.has(surface));
    lines.push(`  --lariv-texture-${surface}-image: ${active ? layer.image : "none"};`);
    lines.push(`  --lariv-texture-${surface}-size: ${active ? layer.size : "auto"};`);
    lines.push(`  --lariv-texture-${surface}-blend: ${active ? layer.blend : "normal"};`);
  }
  return lines.join("\n");
}

export function buildThemeCSS(cfg = themeConfig(), texCfg = textureConfig()) {
  const maxP = maxPregeneratedPriority(cfg);
  const buildBlock = (theme) => {
    const lines = [];
    for (const role of ROLES) {
      const scale = cfg[role];
      const fallback = DEFAULT_THEME_CONFIG[role];
      const start = theme === "dark"
        ? safeParseColor(scale.darkColor, fallback.darkColor)
        : safeParseColor(scale.lightColor, fallback.lightColor);
      const end = safeParseColor(scale.accentColor, fallback.accentColor);
      const step = theme === "dark" ? scale.darkPriorityIncrement : scale.lightPriorityIncrement;
      lines.push(`  --lariv-${role}-start: ${formatOKLab(start)};`);
      lines.push(`  --lariv-${role}-end: ${formatOKLab(end)};`);
      lines.push(`  --lariv-${role}-step: ${step}%;`);
      for (let p = 0; p <= maxP; p++) {
        const c = interpolateOKLab(start, end, p * step);
        lines.push(`  --lariv-${role}-${p}: ${formatOKLab(c)};`);
        lines.push(`  --lariv-${role}-${p}-text: ${contrastTextColor(c)};`);
      }
    }
    lines.push(buildTextureCSS(texCfg, theme, cfg));
    return lines.join("\n");
  };

  return `:root, [data-theme="light"] {\n${buildBlock("light")}\n}\n[data-theme="dark"] {\n${buildBlock("dark")}\n}`;
}

export function installThemeStyles() {
  if (typeof document === "undefined" || !document.head) return;
  let style = document.getElementById(STYLE_ID);
  if (!style) {
    style = document.createElement("style");
    style.id = STYLE_ID;
    document.head.append(style);
  }
  style.textContent = buildThemeCSS(themeConfig(), textureConfig());
}

const dynamicPriorities = new Set();

export function ensurePriorityVar(priority, role = "color") {
  assertPriority(priority);
  const safeRole = ROLES.includes(role) ? role : "color";
  const cfg = themeConfig();
  const maxP = maxPregeneratedPriority(cfg);
  const varName = `--lariv-${safeRole}-${priority}`;
  if (priority <= maxP || typeof document === "undefined" || !document.head) {
    return `var(${varName})`;
  }
  const key = `${safeRole}:${priority}`;
  if (!dynamicPriorities.has(key)) {
    dynamicPriorities.add(key);
    let style = document.getElementById(DYNAMIC_STYLE_ID);
    if (!style) {
      style = document.createElement("style");
      style.id = DYNAMIC_STYLE_ID;
      document.head.append(style);
    }
    const lc = evaluateOKLab(priority, safeRole, "light", cfg);
    const dc = evaluateOKLab(priority, safeRole, "dark", cfg);
    style.textContent += `\n:root, [data-theme="light"] { ${varName}: ${formatOKLab(lc)}; ${varName}-text: ${contrastTextColor(lc)}; }`;
    style.textContent += `\n[data-theme="dark"] { ${varName}: ${formatOKLab(dc)}; ${varName}-text: ${contrastTextColor(dc)}; }`;
  }
  return `var(${varName})`;
}

export function storedTheme() {
  if (typeof localStorage === "undefined") return "light";
  try {
    return localStorage.getItem("theme") === "dark" ? "dark" : "light";
  } catch {
    return "light";
  }
}

export function currentTheme() {
  if (typeof document === "undefined" || !document.body) return "light";
  return document.body.dataset.theme === "dark" ? "dark" : "light";
}

export function setTheme(theme) {
  const next = theme === "dark" ? "dark" : "light";
  if (typeof document !== "undefined" && document.body) {
    document.body.dataset.theme = next;
  }
  if (typeof localStorage !== "undefined") {
    try {
      localStorage.setItem("theme", next);
    } catch {}
  }
  if (typeof document !== "undefined") {
    document.dispatchEvent(new CustomEvent("lariv-theme-changed", { detail: { theme: next } }));
  }
}

export function applyStoredTheme() {
  if (typeof document === "undefined" || !document.body) return;
  document.body.dataset.theme = storedTheme();
}

if (typeof document !== "undefined") {
  installThemeStyles();
  if (document.body) {
    applyStoredTheme();
  } else {
    document.addEventListener("DOMContentLoaded", applyStoredTheme, { once: true });
  }
  if (!globalThis.__larivThemeToggleWired) {
    globalThis.__larivThemeToggleWired = true;
    document.addEventListener("click", (e) => {
      if (!e.target?.closest?.("[data-lariv-theme-toggle]")) return;
      setTheme(currentTheme() === "dark" ? "light" : "dark");
    });
  }
}
