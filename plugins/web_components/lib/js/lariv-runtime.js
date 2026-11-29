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

/**
 * Navigate to a same-origin page using the /nav/... partial endpoint, swapping
 * <lariv-layout-sidebar slot="main"> in place inside the persistent <lariv-layout-topbar>.
 * Falls back to full browser navigation when the response or current page lacks the shell.
 */
export async function navigateTo(url, { pushState = true, replaceState = false } = {}) {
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
  for (const modal of document.querySelectorAll("lariv-modal")) {
    modal.remove();
  }

  if (replaceState) {
    history.replaceState({ larivNav: true }, "", dest.toString());
  } else if (pushState) {
    history.pushState({ larivNav: true }, "", dest.toString());
  }
}

if (typeof window !== "undefined" && !window.__larivNavInstalled) {
  window.__larivNavInstalled = true;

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
    navigateTo(location.href, { pushState: false });
  });
}

const scriptPromises = new Map();

async function fragmentFromResponse(status, text) {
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
  if (pending.length > 0) {
    await Promise.all(pending);
  }
  return { status, nodes };
}

// Scripts from DOMParser are marked unexecutable, so copy each one into
// document.head as a live element. Skips a src that is already loaded and
// awaits in-flight module loads so custom elements register before swap.
function loadScript(parsed) {
  // The route data block is not code, and the page already holds its own copy.
  if (parsed.type === "application/json") return null;
  const src = parsed.getAttribute("src");
  if (src) {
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
  }
  const script = document.createElement("script");
  for (const { name, value } of Array.from(parsed.attributes)) script.setAttribute(name, value);
  script.textContent = parsed.textContent;
  let p = null;
  if (src) {
    const key = new URL(src, location.href).href;
    p = new Promise((resolve) => {
      script.addEventListener("load", resolve, { once: true });
      script.addEventListener("error", resolve, { once: true });
    });
    scriptPromises.set(key, p);
  }
  document.head.appendChild(script);
  return p;
}
