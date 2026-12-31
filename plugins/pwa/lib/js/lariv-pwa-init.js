const SELECTOR = "[data-lariv-pwa-install]";

async function syncButton(el) {
  const prompt = globalThis.__LARIV_PWA_INSTALL_PROMPT__;
  if (!prompt) {
    el.setAttribute("hidden", "");
    return;
  }
  if (typeof navigator.getInstalledRelatedApps === "function") {
    try {
      const apps = await navigator.getInstalledRelatedApps();
      if (Array.isArray(apps) && apps.length > 0) {
        el.setAttribute("hidden", "");
        return;
      }
    } catch (_) {}
  }
  el.removeAttribute("hidden");
}

function syncAll() {
  document.querySelectorAll(SELECTOR).forEach((el) => syncButton(el));
}

if (typeof document !== "undefined" && !globalThis.__larivPwaInstallWired) {
  globalThis.__larivPwaInstallWired = true;

  document.addEventListener("click", async (event) => {
    const el = event.target?.closest?.(SELECTOR);
    if (!el) return;
    event.preventDefault();
    const prompt = globalThis.__LARIV_PWA_INSTALL_PROMPT__;
    if (!prompt) return;
    prompt.prompt();
    try {
      await prompt.userChoice;
    } catch (_) {}
    globalThis.__LARIV_PWA_INSTALL_PROMPT__ = null;
    syncAll();
    document.dispatchEvent(new Event("lariv:pwa-prompt-change"));
  });

  document.addEventListener("lariv:pwa-prompt-change", syncAll);
  window.addEventListener("beforeinstallprompt", syncAll);
  window.addEventListener("appinstalled", syncAll);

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
