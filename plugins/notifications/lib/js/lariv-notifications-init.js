const SELECTOR = "[data-lariv-notifications-button]";

function syncButton(el) {
  const available = "Notification" in window && Notification.permission === "default";
  if (available) {
    el.removeAttribute("hidden");
    el.style.removeProperty("display");
    return;
  }
  el.setAttribute("hidden", "");
  el.style.display = "none";
}

function syncAll() {
  document.querySelectorAll(SELECTOR).forEach(syncButton);
}

if (typeof document !== "undefined" && !globalThis.__larivNotificationsWired) {
  globalThis.__larivNotificationsWired = true;

  document.addEventListener("click", async (event) => {
    const el = event.target?.closest?.(SELECTOR);
    if (!el) return;
    event.preventDefault();
    if (!("Notification" in window) || Notification.permission !== "default") return;
    let permission = Notification.permission;
    try {
      permission = await Notification.requestPermission();
    } catch (_) {
      return;
    }
    document.dispatchEvent(new CustomEvent("lariv:notifications-permission", { detail: { permission } }));
    syncAll();
  });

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
        node.querySelectorAll?.(SELECTOR).forEach(syncButton);
      }
    }
  });
  observer.observe(document.documentElement, { childList: true, subtree: true });
}
