/* lariv pwa default service worker */
const OFFLINE_BASE = "/offline";

function larivPwaCacheName(scopeUrl) {
  try {
    const path = new URL(scopeUrl, self.location.origin).pathname || "/";
    if (path === "/") return "lariv-pwa-v1";
    const key = path.replace(/^\/+|\/+$/g, "").replace(/\//g, "-") || "scoped";
    return "lariv-pwa-v1-" + key;
  } catch (_) {
    return "lariv-pwa-v1";
  }
}

function larivOfflineUrl(scopeUrl) {
  try {
    const path = new URL(scopeUrl, self.location.origin).pathname || "/";
    if (path === "/") return OFFLINE_BASE;
    const scope = path.endsWith("/") ? path.slice(0, -1) : path;
    return OFFLINE_BASE + "?scope=" + encodeURIComponent(scope || "/");
  } catch (_) {
    return OFFLINE_BASE;
  }
}

const CACHE_NAME = larivPwaCacheName(self.registration.scope);
const OFFLINE_URL = larivOfflineUrl(self.registration.scope);

self.addEventListener("install", (event) => {
  event.waitUntil(
    caches.open(CACHE_NAME).then((cache) => cache.addAll([OFFLINE_URL]))
  );
  self.skipWaiting();
});

self.addEventListener("activate", (event) => {
  event.waitUntil(self.clients.claim());
});

self.addEventListener("fetch", (event) => {
  const req = event.request;
  if (req.method !== "GET") return;

  const url = new URL(req.url);
  if (url.origin === self.location.origin && url.pathname.startsWith("/web-components/")) {
    event.respondWith(
      caches.open(CACHE_NAME).then(async (cache) => {
        if (url.searchParams.has("v")) {
          const cached = await cache.match(req);
          if (cached) return cached;
        }
        const res = await fetch(req);
        if (res.ok && url.searchParams.has("v")) {
          cache.put(req, res.clone());
        }
        return res;
      })
    );
    return;
  }

  if (req.mode !== "navigate") return;

  event.respondWith(
    fetch(req).catch(async () => {
      const cache = await caches.open(CACHE_NAME);
      const cached = await cache.match(OFFLINE_URL);
      if (cached) return cached;
      throw new Error("Network error");
    })
  );
});
