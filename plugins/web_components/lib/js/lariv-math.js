let katexPromise = null;

function katexConfig() {
  const node = document.querySelector("script[data-lariv-routes]");
  let tmpl = "/web-components/katex/{name...}";
  let version = "";
  if (node) {
    try {
      const routes = JSON.parse(node.textContent || "{}");
      if (routes.katex) tmpl = routes.katex;
      if (routes.katexVersion) version = routes.katexVersion;
    } catch {}
  }
  const urlFor = (name) => {
    const base = tmpl.replace(/\{name(?:\.\.\.)?\}/, name);
    return version ? `${base}?v=${encodeURIComponent(version)}` : base;
  };
  return {
    jsURL: urlFor("katex.min.js"),
    cssURL: urlFor("katex.css"),
  };
}

function runtimeNonce() {
  const rt = document.head.querySelector("script[nonce]");
  return rt ? rt.nonce || rt.getAttribute("nonce") || "" : "";
}

function ensureStylesheet(target, href) {
  if (!target || target.querySelector("link[data-lariv-katex]")) return;
  const link = document.createElement("link");
  link.rel = "stylesheet";
  link.href = href;
  link.dataset.larivKatex = "1";
  target.appendChild(link);
}

function loadKatex() {
  if (globalThis.katex && typeof globalThis.katex.render === "function") {
    return Promise.resolve(globalThis.katex);
  }
  if (katexPromise) return katexPromise;
  const { jsURL } = katexConfig();
  katexPromise = new Promise((resolve, reject) => {
    const script = document.createElement("script");
    script.src = jsURL;
    script.async = true;
    const nonce = runtimeNonce();
    if (nonce) script.setAttribute("nonce", nonce);
    script.addEventListener("load", () => {
      if (globalThis.katex && typeof globalThis.katex.render === "function") {
        resolve(globalThis.katex);
      } else {
        katexPromise = null;
        reject(new Error("katex loaded without global katex.render"));
      }
    }, { once: true });
    script.addEventListener("error", () => {
      katexPromise = null;
      reject(new Error(`failed to load ${jsURL}`));
    }, { once: true });
    document.head.appendChild(script);
  });
  return katexPromise;
}

function stripDelimiters(raw) {
  const s = raw.trim();
  if (s.startsWith("\\(") && s.endsWith("\\)") && s.length >= 4) {
    return { tex: s.slice(2, -2), display: false };
  }
  if (s.startsWith("\\[") && s.endsWith("\\]") && s.length >= 4) {
    return { tex: s.slice(2, -2), display: true };
  }
  if (s.startsWith("$$") && s.endsWith("$$") && s.length >= 4) {
    return { tex: s.slice(2, -2), display: true };
  }
  if (s.startsWith("$") && s.endsWith("$") && s.length >= 2) {
    return { tex: s.slice(1, -1), display: false };
  }
  return { tex: s, display: false };
}

/**
 * Render LaTeX formulas inside `.math` elements under `root` using self-hosted KaTeX.
 * Lazily loads KaTeX JS and CSS only when math elements are present.
 * Registers katex.css in document.head (for @font-face and light DOM) and in the
 * containing ShadowRoot when `root` lives inside Shadow DOM.
 */
export async function renderMath(root) {
  if (!root || typeof root.querySelectorAll !== "function") return;
  const nodes = root.querySelectorAll(".math");
  if (nodes.length === 0) return;

  const { cssURL } = katexConfig();
  ensureStylesheet(document.head, cssURL);
  const rootNode = typeof root.getRootNode === "function" ? root.getRootNode() : null;
  if (typeof ShadowRoot !== "undefined" && rootNode instanceof ShadowRoot) {
    ensureStylesheet(rootNode, cssURL);
  }

  let katex;
  try {
    katex = await loadKatex();
  } catch {
    return;
  }

  for (const el of nodes) {
    if (!el.isConnected) continue;
    const raw = el.dataset.larivMathSrc ?? el.textContent ?? "";
    if (el.dataset.larivMathRendered === "1" && el.dataset.larivMathSrc === raw) {
      continue;
    }
    const { tex, display } = stripDelimiters(raw);
    const displayMode = el.classList.contains("display") || display;
    el.dataset.larivMathSrc = raw;
    try {
      katex.render(tex, el, {
        displayMode,
        throwOnError: true,
        trust: false,
        strict: "ignore",
      });
      el.dataset.larivMathRendered = "1";
    } catch {
      // Keep raw LaTeX source readable without injecting hardcoded error colors
      // (important during incomplete streaming chunks in llm_assistant).
      el.textContent = raw;
      el.dataset.larivMathRendered = "0";
    }
  }
}
