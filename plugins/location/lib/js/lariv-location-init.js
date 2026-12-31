const SELECTOR = "[data-lariv-location-button]";
const coarseOptions = { enableHighAccuracy: false, maximumAge: 300000, timeout: 10000 };
const fineOptions = { enableHighAccuracy: true, maximumAge: 0, timeout: 20000 };

let pending = false;
let settled = "";
let watching = false;

function locate(options) {
  return new Promise((resolve) => {
    navigator.geolocation.getCurrentPosition(
      () => resolve("granted"),
      (error) => resolve(error?.code === 1 ? "denied" : "error"),
      options,
    );
  });
}

// Coarse and fine are separate geolocation requests. The browser shows one
// permission prompt; enableHighAccuracy selects approximate or precise location.
async function requestFineAndCoarse() {
  const [coarse, fine] = await Promise.all([locate(coarseOptions), locate(fineOptions)]);
  let permission = "prompt";
  if (coarse === "granted" || fine === "granted") permission = "granted";
  else if (coarse === "denied" || fine === "denied") permission = "denied";
  return { permission, coarse, fine };
}

async function permissionState() {
  if (!("geolocation" in navigator)) return "unsupported";
  if (settled === "granted" || settled === "denied") return settled;
  if (!navigator.permissions?.query) return "prompt";
  try {
    const perm = await navigator.permissions.query({ name: "geolocation" });
    return perm.state;
  } catch (_) {
    return "prompt";
  }
}

async function syncButton(el) {
  const state = await permissionState();
  if (!el.isConnected) return;
  if (state === "prompt") {
    el.removeAttribute("hidden");
    el.style.removeProperty("display");
    return;
  }
  el.setAttribute("hidden", "");
  el.style.display = "none";
}

function syncAll() {
  document.querySelectorAll(SELECTOR).forEach((el) => syncButton(el));
}

function watchPermission() {
  if (watching || !navigator.permissions?.query) return;
  watching = true;
  navigator.permissions
    .query({ name: "geolocation" })
    .then((perm) => {
      perm.addEventListener("change", () => {
        settled = perm.state;
        syncAll();
      });
    })
    .catch(() => {});
}

if (typeof document !== "undefined" && !globalThis.__larivLocationWired) {
  globalThis.__larivLocationWired = true;

  document.addEventListener("click", async (event) => {
    const el = event.target?.closest?.(SELECTOR);
    if (!el) return;
    event.preventDefault();
    if (!("geolocation" in navigator) || pending) return;
    if ((await permissionState()) !== "prompt") return;
    pending = true;
    try {
      const detail = await requestFineAndCoarse();
      settled = detail.permission;
      document.dispatchEvent(new CustomEvent("lariv:location-permission", { detail }));
    } catch (_) {
      return;
    } finally {
      pending = false;
      syncAll();
    }
  });

  watchPermission();
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", syncAll, { once: true });
  } else {
    syncAll();
  }

  const observer = new MutationObserver((mutations) => {
    for (const m of mutations) {
      for (const node of m.addedNodes) {
        if (node.nodeType !== 1) continue;
        if (node.matches?.(SELECTOR)) syncButton(node);
        node.querySelectorAll?.(SELECTOR).forEach((el) => syncButton(el));
      }
    }
  });
  observer.observe(document.documentElement, { childList: true, subtree: true });
}
