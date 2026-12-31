import assert from "node:assert/strict";
import test from "node:test";
import {
  DEFAULT_TEXTURE_CONFIG,
  DEFAULT_THEME_CONFIG,
  buildTextureCSS,
  buildTextureLayer,
  buildThemeCSS,
  contrastTextColor,
  interpolateOKLab,
  maxPregeneratedPriority,
  oklabToLinearSRGB,
  parseColor,
  parseOKLab,
  priorityColor,
  priorityHex,
  priorityTextColor,
} from "./js/lariv-theme.js";

test("parseOKLab parses unitless and percentage components", () => {
  const c = parseOKLab("oklab(50% -25% 50%)");
  assert.equal(c.L, 0.5);
  assert.ok(Math.abs(c.a - -0.1) < 1e-9);
  assert.ok(Math.abs(c.b - 0.2) < 1e-9);
  assert.throws(() => parseOKLab("#ffffff"));
  assert.throws(() => parseOKLab("oklab(1.5 0 0)"));
});

test("parseColor accepts #hex and oklab()", () => {
  const yellow = parseColor("#ffde59");
  assert.ok(Math.abs(yellow.L - 0.9045) < 0.002);
  assert.ok(Math.abs(yellow.b - 0.152) < 0.002);
  assert.equal(priorityHex(0, "color", "light", {
    ...DEFAULT_THEME_CONFIG,
    color: { ...DEFAULT_THEME_CONFIG.color, lightColor: "#ffde59", darkColor: "#241e0a" },
  }), "#ffde59");
  const white = parseColor("#fff");
  assert.ok(Math.abs(white.L - 1) < 1e-6 && Math.abs(white.a) < 1e-6 && Math.abs(white.b) < 1e-6);
  assert.throws(() => parseColor(""));
});

test("interpolateOKLab clamps percent to [0, 100]", () => {
  const a = { L: 0.2, a: 0, b: 0 };
  const b = { L: 1.0, a: 0.2, b: -0.2 };
  assert.deepEqual(interpolateOKLab(a, b, 0), a);
  assert.deepEqual(interpolateOKLab(a, b, 100), b);
  assert.deepEqual(interpolateOKLab(a, b, 250), b);
  assert.deepEqual(interpolateOKLab(a, b, -10), a);
  const mid = interpolateOKLab(a, b, 50);
  assert.ok(Math.abs(mid.L - 0.6) < 1e-9);
  assert.ok(Math.abs(mid.a - 0.1) < 1e-9);
  assert.ok(Math.abs(mid.b - -0.1) < 1e-9);
});

test("priorityColor moves light->accent in light mode and dark->accent in dark mode", () => {
  const cfg = {
    color: {
      lightColor: "oklab(1.0000 0.0000 0.0000)",
      darkColor: "oklab(0.0000 0.0000 0.0000)",
      accentColor: "oklab(0.5000 0.1000 -0.1000)",
      lightPriorityIncrement: 50,
      darkPriorityIncrement: 25,
    },
    danger: DEFAULT_THEME_CONFIG.danger,
    success: DEFAULT_THEME_CONFIG.success,
    selection: DEFAULT_THEME_CONFIG.selection,
  };
  assert.equal(priorityColor(0, "color", "light", cfg), "oklab(1.0000 0.0000 0.0000)");
  assert.equal(priorityColor(1, "color", "light", cfg), "oklab(0.7500 0.0500 -0.0500)");
  assert.equal(priorityColor(2, "color", "light", cfg), "oklab(0.5000 0.1000 -0.1000)");
  assert.equal(priorityColor(9, "color", "light", cfg), "oklab(0.5000 0.1000 -0.1000)");

  assert.equal(priorityColor(0, "color", "dark", cfg), "oklab(0.0000 0.0000 0.0000)");
  assert.equal(priorityColor(2, "color", "dark", cfg), "oklab(0.2500 0.0500 -0.0500)");
  assert.equal(priorityColor(4, "color", "dark", cfg), "oklab(0.5000 0.1000 -0.1000)");
  assert.equal(priorityColor(10, "color", "dark", cfg), "oklab(0.5000 0.1000 -0.1000)");

  assert.throws(() => priorityColor(-1, "color", "light", cfg), RangeError);
  assert.throws(() => priorityColor(1.5, "color", "light", cfg), RangeError);
});

test("contrastTextColor returns strictly black or white with WCAG >= 4.5:1 across all defaults", () => {
  for (const role of ["color", "danger", "success", "selection"]) {
    for (const theme of ["light", "dark"]) {
      for (let p = 0; p <= 20; p++) {
        const bgStr = priorityColor(p, role, theme, DEFAULT_THEME_CONFIG);
        const text = priorityTextColor(p, role, theme, DEFAULT_THEME_CONFIG);
        assert.ok(text === "#000000" || text === "#ffffff", `unexpected text color ${text}`);

        const [r, g, b] = oklabToLinearSRGB(parseOKLab(bgStr));
        const lum = 0.2126 * r + 0.7152 * g + 0.0722 * b;
        const ratio = text === "#ffffff" ? 1.05 / (lum + 0.05) : (lum + 0.05) / 0.05;
        assert.ok(ratio >= 4.5, `${role} ${theme} p=${p} contrast ${ratio.toFixed(2)} < 4.5`);
      }
    }
  }
  assert.equal(contrastTextColor(parseOKLab("oklab(1 0 0)")), "#000000");
  assert.equal(contrastTextColor(parseOKLab("oklab(0 0 0)")), "#ffffff");
  assert.match(priorityHex(4, "selection", "light", DEFAULT_THEME_CONFIG), /^#[0-9a-f]{6}$/);
});

test("maxPregeneratedPriority and buildThemeCSS respect percentage-per-step increments", () => {
  assert.equal(maxPregeneratedPriority(DEFAULT_THEME_CONFIG), 20);
  const fine = {
    ...DEFAULT_THEME_CONFIG,
    color: { ...DEFAULT_THEME_CONFIG.color, lightPriorityIncrement: 2 },
  };
  assert.equal(maxPregeneratedPriority(fine), 50);

  const coarse = {
    ...DEFAULT_THEME_CONFIG,
    color: { ...DEFAULT_THEME_CONFIG.color, lightPriorityIncrement: 25, darkPriorityIncrement: 25 },
    danger: { ...DEFAULT_THEME_CONFIG.danger, lightPriorityIncrement: 25, darkPriorityIncrement: 25 },
    success: { ...DEFAULT_THEME_CONFIG.success, lightPriorityIncrement: 25, darkPriorityIncrement: 25 },
    selection: { ...DEFAULT_THEME_CONFIG.selection, lightPriorityIncrement: 25, darkPriorityIncrement: 25 },
  };
  assert.equal(maxPregeneratedPriority(coarse), 20);

  const css = buildThemeCSS(DEFAULT_THEME_CONFIG);
  assert.ok(css.includes(':root, [data-theme="light"]'));
  assert.ok(css.includes('[data-theme="dark"]'));
  assert.ok(css.includes("--lariv-color-0:"));
  assert.ok(css.includes("--lariv-color-0-text:"));
  assert.ok(css.includes("--lariv-danger-4:"));
  assert.ok(css.includes("--lariv-success-2-text:"));
  assert.ok(css.includes("--lariv-selection-20:"));
});

test("buildTextureLayer and buildTextureCSS support all presets and surface scoping", () => {
  assert.equal(buildTextureLayer({ ...DEFAULT_TEXTURE_CONFIG, preset: "none" }, "light").image, "none");

  const paper = buildTextureLayer({
    ...DEFAULT_TEXTURE_CONFIG,
    preset: "paper",
    opacity: 0.12,
    frequency: 0.65,
    octaves: 4,
    tileSize: 256,
    seed: 1,
    blendMode: "",
  }, "light");
  assert.ok(paper.image.includes("feTurbulence"));
  assert.ok(paper.image.includes("stitchTiles%3D%22stitch%22"));
  assert.ok(paper.image.includes("filterUnits%3D%22userSpaceOnUse%22"));
  assert.ok(paper.image.includes("id%3D%22mottle%22"));
  assert.ok(!paper.image.includes("radial-gradient"));
  assert.equal(paper.size, "256px 256px");
  assert.equal(paper.blend, "multiply");

  const paperDark = buildTextureLayer({ ...DEFAULT_TEXTURE_CONFIG, preset: "paper", blendMode: "" }, "dark");
  assert.equal(paperDark.blend, "screen");

  for (const preset of ["noise", "linen", "dots", "grid", "ruled"]) {
    const layer = buildTextureLayer({ ...DEFAULT_TEXTURE_CONFIG, preset, opacity: 0.1 }, "light", "background", DEFAULT_THEME_CONFIG);
    assert.notEqual(layer.image, "none");
    assert.ok(!layer.image.includes("color-mix"), `${preset} should not rely on nested color-mix inside custom property`);
  }

  const darkDots = buildTextureLayer({ ...DEFAULT_TEXTURE_CONFIG, preset: "dots", opacity: 0.12 }, "dark", "background", DEFAULT_THEME_CONFIG);
  assert.ok(darkDots.image.includes("rgba(255, 255, 255, 0.120)"));
  const lightDots = buildTextureLayer({ ...DEFAULT_TEXTURE_CONFIG, preset: "dots", opacity: 0.12 }, "light", "background", DEFAULT_THEME_CONFIG);
  assert.ok(lightDots.image.includes("rgba(0, 0, 0, 0.120)"));

  const custom = buildTextureLayer({ ...DEFAULT_TEXTURE_CONFIG, preset: "custom", css: 'url("/static/paper.png")' }, "light");
  assert.equal(custom.image, 'url("/static/paper.png")');

  const scoped = buildTextureCSS({ ...DEFAULT_TEXTURE_CONFIG, preset: "dots", surfaces: ["background", "topbar"] }, "light");
  assert.ok(scoped.includes("--lariv-texture-background-image: radial-gradient"));
  assert.ok(scoped.includes("--lariv-texture-topbar-image: radial-gradient"));
  assert.ok(scoped.includes("--lariv-texture-tables-image: none;"));
  assert.ok(scoped.includes("--lariv-texture-left-sidebar-image: none;"));

  const all = buildTextureCSS({ ...DEFAULT_TEXTURE_CONFIG, preset: "grid", surfaces: ["all"] }, "light");
  for (const s of ["background", "tables", "left-sidebar", "right-sidebar", "topbar"]) {
    assert.ok(all.includes(`--lariv-texture-${s}-image: linear-gradient`), `missing ${s}`);
  }
});
