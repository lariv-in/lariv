// Shared dark-mode plumbing for lariv components.
//
// Components used to style dark mode with `:host-context([data-theme="dark"])`,
// which Firefox and Safari don't support. Components read the --lariv-* custom
// properties, which do inherit through shadow DOM, so dark mode is expressed by
// setting those properties under any ancestor with data-theme="dark".
//
// The app shell owns the theme: <body :data-theme> is bound to Alpine state that
// is seeded from localStorage "theme" (see shell_base_body). DaisyUI's theme
// variables resolve on the nearest ancestor, so a data-theme on <html> is
// overridden by body's own data-theme="light". Read and write the shell's state
// instead of touching <html>. Pages without the shell (no Alpine) get the
// attribute on <body> directly.

const STYLE_ID = "lariv-theme-vars";
if (!document.getElementById(STYLE_ID)) {
  const style = document.createElement("style");
  style.id = STYLE_ID;
  style.textContent = `[data-theme="dark"] {
  --lariv-base-100: #1d232a;
  --lariv-base-200: #191e24;
  --lariv-base-300: #15191e;
  --lariv-base-content: #a6adbb;
  --lariv-primary: #661ae6;
  --lariv-primary-content: #ffffff;
}`;
  document.head.append(style);
}

function shellState() {
  return window.Alpine?.$data(document.body);
}

export function storedTheme() {
  return localStorage.getItem("theme") === "dark" ? "dark" : "light";
}

export function currentTheme() {
  const state = shellState();
  const theme = state ? state.theme : document.body.dataset.theme;
  return theme === "dark" ? "dark" : "light";
}

export function setTheme(theme) {
  const state = shellState();
  if (state) state.theme = theme;
  else document.body.dataset.theme = theme;
  localStorage.setItem("theme", theme);
}

// Pages without the Alpine shell have nothing else to restore the saved theme.
export function applyStoredTheme() {
  if (!shellState()) document.body.dataset.theme = storedTheme();
}
