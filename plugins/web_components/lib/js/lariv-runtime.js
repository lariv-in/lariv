import "./lariv-theme.js";
import { renderMath } from "./lariv-math.js";

export function partialURL(url) {
  const u = new URL(url, location.href);
  if (u.origin === location.origin && !u.pathname.startsWith("/partials/")) {
    u.pathname = "/partials" + (u.pathname.startsWith("/") ? u.pathname : "/" + u.pathname);
  }
  return u.toString();
}

export function navURL(url) {
  const u = new URL(url, location.href);
  if (u.origin === location.origin && !u.pathname.startsWith("/nav/")) {
    u.pathname = "/nav" + (u.pathname.startsWith("/") ? u.pathname : "/" + u.pathname);
  }
  return u.toString();
}

/**
 * Fetch a fragment for partial updates.
 * On redirect, assigns location and returns null.
 * Otherwise returns { status, nodes } from the response body children.
 * Script tags are moved to document.head so their components register.
 */
export async function fetchFragment(url, init = {}) {
  const method = (init.method || "GET").toUpperCase();
  const target = method === "GET" || method === "QUERY" ? partialURL(url) : url;
  const response = await fetch(target, init);
  if (response.redirected) {
    location.assign(response.url);
    return null;
  }
  if (
    response.status === 404 &&
    method === "GET" &&
    !init.body &&
    new URL(target, location.href).origin === location.origin
  ) {
    if (await recoverFrom404(url)) {
      return null;
    }
  }
  return await fragmentFromResponse(response.status, await response.text());
}

/**
 * Send a body with XMLHttpRequest, so the upload can report progress.
 * method defaults to POST; forms pass their own method (e.g. QUERY).
 * onUploadProgress(loaded, total) runs as the request body is sent.
 * Resolves like fetchFragment: null after a redirect, otherwise { status, nodes }.
 */
export function postFragment(url, body, { method = "POST", onUploadProgress } = {}) {
  const upper = method.toUpperCase();
  const target = upper === "QUERY" ? partialURL(url) : url;
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open(method, target);
    xhr.responseType = "text";
    if (onUploadProgress) {
      xhr.upload.onprogress = (event) => {
        if (event.lengthComputable) onUploadProgress(event.loaded, event.total);
      };
    }
    xhr.onload = () => {
      const requested = new URL(target, location.href).href;
      if (xhr.responseURL && xhr.responseURL !== requested) {
        const dest = new URL(xhr.responseURL, location.href);
        if (dest.origin === location.origin && document.querySelector("lariv-layout-topbar > [slot='main']")) {
          navigateTo(dest.toString()).then(() => resolve(null));
          return;
        }
        location.assign(xhr.responseURL);
        resolve(null);
        return;
      }
      fragmentFromResponse(xhr.status, xhr.responseText).then(resolve, reject);
    };
    xhr.onerror = () => reject(new TypeError("network request failed"));
    xhr.send(body);
  });
}

let navSeq = 0;

const NAV_HISTORY_KEY = "lariv:navHistory";
const MAX_NAV_HISTORY = 50;
let memoryNavHistory = { entries: [], index: -1 };

function routeKey(url) {
  const u = new URL(url, location.href);
  return u.origin + u.pathname + u.search;
}

function readNavHistory() {
  try {
    if (typeof sessionStorage !== "undefined") {
      const raw = sessionStorage.getItem(NAV_HISTORY_KEY);
      if (raw) {
        const parsed = JSON.parse(raw);
        if (Array.isArray(parsed?.entries) && typeof parsed.index === "number") {
          const index = Math.max(-1, Math.min(parsed.index, parsed.entries.length - 1));
          return { entries: parsed.entries.filter((e) => typeof e === "string"), index };
        }
      }
    }
  } catch {}
  return {
    entries: [...memoryNavHistory.entries],
    index: Math.max(-1, Math.min(memoryNavHistory.index, memoryNavHistory.entries.length - 1)),
  };
}

function writeNavHistory(state) {
  let entries = state.entries;
  let index = state.index;
  if (entries.length > MAX_NAV_HISTORY) {
    const excess = entries.length - MAX_NAV_HISTORY;
    entries = entries.slice(excess);
    index = Math.max(-1, index - excess);
  }
  const next = { entries, index };
  memoryNavHistory = next;
  try {
    if (typeof sessionStorage !== "undefined") {
      sessionStorage.setItem(NAV_HISTORY_KEY, JSON.stringify(next));
    }
  } catch {}
}

function recordNavHistory(url, { replace = false, pop = false } = {}) {
  let u;
  try {
    u = new URL(url, location.href);
  } catch {
    return;
  }
  if (u.origin !== location.origin) return;
  if (u.protocol !== "http:" && u.protocol !== "https:") return;

  const href = u.toString();
  const state = readNavHistory();
  if (pop) {
    let found = -1;
    for (let i = Math.min(state.index, state.entries.length - 1); i >= 0; i--) {
      if (state.entries[i] === href) {
        found = i;
        break;
      }
    }
    if (found === -1) {
      found = state.entries.lastIndexOf(href);
    }
    if (found !== -1) {
      state.index = found;
    } else {
      state.entries = state.entries.slice(0, state.index + 1);
      state.entries.push(href);
      state.index = state.entries.length - 1;
    }
  } else if (replace) {
    if (state.index >= 0 && state.index < state.entries.length) {
      state.entries[state.index] = href;
    } else {
      state.entries.push(href);
      state.index = state.entries.length - 1;
    }
  } else {
    if (state.index >= 0 && state.entries[state.index] === href) return;
    state.entries = state.entries.slice(0, state.index + 1);
    state.entries.push(href);
    state.index = state.entries.length - 1;
  }
  writeNavHistory(state);
}

/**
 * Search backwards through recorded same-origin history using bodyless GET
 * requests to find the last page that does not return 404, and navigate to it.
 */
async function recoverFrom404(failedUrl, expectedSeq = navSeq) {
  let failed;
  try {
    failed = new URL(failedUrl, location.href);
  } catch {
    return false;
  }
  if (failed.origin !== location.origin) return false;

  const state = readNavHistory();
  const currentIndex = Math.min(state.index, state.entries.length - 1);
  const probed404 = new Set([routeKey(failed.toString())]);

  for (let i = currentIndex; i >= 0; i--) {
    let candidateURL;
    try {
      candidateURL = new URL(state.entries[i], location.href);
    } catch {
      continue;
    }
    if (candidateURL.origin !== location.origin) continue;
    if (candidateURL.protocol !== "http:" && candidateURL.protocol !== "https:") continue;

    const key = routeKey(candidateURL.toString());
    if (probed404.has(key)) continue;

    let probe;
    try {
      probe = await fetch(navURL(candidateURL.toString()), { method: "GET" });
    } catch {
      continue;
    }
    if (expectedSeq !== navSeq) return false;

    if (probe.status !== 404) {
      const stepsBack = currentIndex - i;
      state.index = i;
      writeNavHistory(state);
      if (stepsBack > 0) {
        history.go(-stepsBack);
      } else {
        await navigateTo(candidateURL.toString(), {
          pushState: false,
          replaceState: true,
          allow404Fallback: false,
        });
      }
      return true;
    }
    probed404.add(key);
  }
  return false;
}

/**
 * Navigate to a same-origin page using the /nav/... partial endpoint, swapping
 * <lariv-layout-sidebar slot="main"> in place inside the persistent <lariv-layout-topbar>.
 * Falls back to full browser navigation when the response or current page lacks the shell.
 */
export async function navigateTo(url, { pushState = true, replaceState = false, allow404Fallback = true } = {}) {
  const dest = new URL(url, location.href);
  if (dest.origin !== location.origin) {
    location.assign(dest.toString());
    return;
  }
  const topbar = document.querySelector("lariv-layout-topbar");
  const currentMain = topbar?.querySelector(":scope > [slot='main']");
  if (!currentMain) {
    location.assign(dest.toString());
    return;
  }

  const seq = ++navSeq;
  let response;
  try {
    response = await fetch(navURL(dest.toString()), { method: "GET" });
  } catch {
    location.assign(dest.toString());
    return;
  }
  if (seq !== navSeq) return;
  if (response.status === 404 && allow404Fallback) {
    const responseOrigin = new URL(response.url || dest.toString(), location.href).origin;
    if (responseOrigin === location.origin && (await recoverFrom404(dest.toString(), seq))) {
      return;
    }
    if (seq !== navSeq) return;
  }
  if (response.redirected || !response.ok) {
    location.assign(response.redirected ? response.url : dest.toString());
    return;
  }

  const { nodes } = await fragmentFromResponse(response.status, await response.text());
  if (seq !== navSeq) return;

  let nextMain = null;
  for (const node of nodes) {
    if (node.nodeType !== 1) continue;
    if (node.getAttribute("slot") === "main") {
      nextMain = node;
      break;
    }
    const nested = node.querySelector?.("[slot='main']");
    if (nested) {
      nextMain = nested;
      break;
    }
  }
  if (!nextMain) {
    location.assign(dest.toString());
    return;
  }

  const nextTitle = nextMain.getAttribute("data-lariv-title");
  if (nextTitle) document.title = nextTitle;
  currentMain.replaceWith(nextMain);
  renderMath(nextMain);
  for (const modal of document.querySelectorAll("lariv-modal")) {
    modal.remove();
  }

  if (replaceState) {
    history.replaceState({ larivNav: true }, "", dest.toString());
    recordNavHistory(dest.toString(), { replace: true });
  } else if (pushState) {
    history.pushState({ larivNav: true }, "", dest.toString());
    recordNavHistory(dest.toString());
  } else {
    recordNavHistory(dest.toString(), { pop: true });
  }
}

if (typeof window !== "undefined" && !window.__larivNavInstalled) {
  window.__larivNavInstalled = true;
  recordNavHistory(location.href);

  document.addEventListener("click", (e) => {
    if (e.defaultPrevented || e.button !== 0) return;
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;

    let anchor = null;
    for (const el of e.composedPath()) {
      if (!(el instanceof Element)) continue;
      if (el.localName === "lariv-button-link" && el.getAttribute("label") === "Cancel") {
        const modal = el.closest("lariv-modal");
        if (modal) {
          e.preventDefault();
          modal.remove();
          return;
        }
      }
      if (el.hasAttribute("data-lariv-full-reload")) return;
      if (!anchor && el instanceof HTMLAnchorElement && el.hasAttribute("href")) {
        anchor = el;
      }
    }
    if (!anchor) return;
    if (anchor.hasAttribute("download")) return;
    const target = anchor.getAttribute("target");
    if (target && target !== "_self") return;
    if (anchor.hasAttribute("data-lariv-sort") || anchor.hasAttribute("data-lariv-reload")) return;
    if (anchor.closest("lariv-table-pagination")) return;

    const url = new URL(anchor.href, location.href);
    if (url.origin !== location.origin) return;
    if (url.protocol !== "http:" && url.protocol !== "https:") return;
    if (url.pathname === location.pathname && url.search === location.search && url.hash) return;

    e.preventDefault();
    navigateTo(url.toString());
  });

  window.addEventListener("popstate", () => {
    recordNavHistory(location.href, { pop: true });
    navigateTo(location.href, { pushState: false });
  });
}

const scriptPromises = new Map();

let cachedRoutes;
function clientRoutes() {
  if (!cachedRoutes) {
    const el = document.querySelector("script[data-lariv-routes]");
    if (el) {
      try {
        cachedRoutes = JSON.parse(el.textContent);
      } catch {}
    }
  }
  return cachedRoutes || null;
}

let cachedVersions;
function componentVersions() {
  if (cachedVersions === undefined) {
    const el = document.querySelector("script[data-lariv-versions]");
    if (el) {
      try {
        cachedVersions = JSON.parse(el.textContent);
      } catch {
        cachedVersions = null;
      }
    } else {
      cachedVersions = null;
    }
  }
  return cachedVersions;
}

function componentScriptURL(tag) {
  const routes = clientRoutes();
  if (!routes || typeof routes.component !== "string" || !routes.component) return null;
  const versions = componentVersions();
  if (versions) {
    if (!Object.prototype.hasOwnProperty.call(versions, tag)) return null;
    const base = routes.component.replace("{name}", `${tag}.js`);
    const v = versions[tag];
    return v ? `${base}?v=${encodeURIComponent(v)}` : base;
  }
  return routes.component.replace("{name}", `${tag}.js`);
}

function collectCustomElementTags(root, tags = new Set()) {
  if (!root) return tags;
  const visit = (node) => {
    if (node.nodeType === 1) {
      const name = node.localName;
      if (name && name.includes("-")) {
        tags.add(name);
      }
      if (node instanceof HTMLTemplateElement && node.content) {
        visit(node.content);
      }
    }
    for (let child = node.firstChild; child; child = child.nextSibling) {
      visit(child);
    }
  };
  visit(root);
  return tags;
}

function loadComponentScript(tag) {
  if (customElements.get(tag)) return null;
  const src = componentScriptURL(tag);
  if (!src) return null;
  return loadScriptURL(src);
}

export async function ensureComponents(root) {
  const tags = collectCustomElementTags(root);
  const pending = [];
  for (const tag of tags) {
    const p = loadComponentScript(tag);
    if (p) pending.push(p);
  }
  if (pending.length > 0) {
    await Promise.all(pending);
  }
}

export async function fragmentFromResponse(status, text) {
  const doc = new DOMParser().parseFromString(text, "text/html");
  const pending = [];
  for (const node of Array.from(doc.head.childNodes)) {
    if (node instanceof HTMLScriptElement) {
      const p = loadScript(node);
      if (p) pending.push(p);
    }
  }
  const nodes = [];
  for (const node of Array.from(doc.body.childNodes)) {
    if (node instanceof HTMLScriptElement) {
      const p = loadScript(node);
      if (p) pending.push(p);
    } else {
      nodes.push(node);
    }
  }
  const tags = collectCustomElementTags(doc.documentElement);
  for (const tag of tags) {
    const p = loadComponentScript(tag);
    if (p) pending.push(p);
  }
  if (pending.length > 0) {
    await Promise.all(pending);
  }
  return { status, nodes };
}

function loadScriptURL(src, attrs) {
  const key = new URL(src, location.href).href;
  if (scriptPromises.has(key)) {
    return scriptPromises.get(key);
  }
  const existing = Array.from(document.head.querySelectorAll("script[src]")).find(
    (s) => new URL(s.getAttribute("src"), location.href).href === key,
  );
  if (existing) {
    if (document.readyState !== "loading") {
      const resolved = Promise.resolve();
      scriptPromises.set(key, resolved);
      return resolved;
    }
    const p = new Promise((resolve) => {
      document.addEventListener("DOMContentLoaded", resolve, { once: true });
    });
    scriptPromises.set(key, p);
    return p;
  }
  const script = document.createElement("script");
  if (attrs) {
    for (const { name, value } of attrs) script.setAttribute(name, value);
  } else {
    script.type = "module";
    script.src = src;
  }
  const p = new Promise((resolve) => {
    script.addEventListener("load", resolve, { once: true });
    script.addEventListener("error", resolve, { once: true });
  });
  scriptPromises.set(key, p);
  document.head.appendChild(script);
  return p;
}

// Scripts from DOMParser are marked unexecutable, so copy each one into
// document.head as a live element. Skips a src that is already loaded and
// awaits in-flight module loads so custom elements register before swap.
function loadScript(parsed) {
  // The route and version data blocks are not code, and the page already holds its own copies.
  if (parsed.type === "application/json") return null;
  const src = parsed.getAttribute("src");
  if (src) {
    return loadScriptURL(src, Array.from(parsed.attributes));
  }
  const script = document.createElement("script");
  for (const { name, value } of Array.from(parsed.attributes)) script.setAttribute(name, value);
  script.textContent = parsed.textContent;
  document.head.appendChild(script);
  return null;
}

if (typeof document !== "undefined") {
  const initPage = () => {
    ensureComponents(document.documentElement);
    renderMath(document.body || document.documentElement);
  };
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", initPage, { once: true });
  } else {
    initPage();
  }
}
