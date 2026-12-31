import "./lariv-chat.js";
import "./lariv-chat-context.js";
import "./lariv-button-modal.js";
import { fetchFragment } from "./lariv-runtime.js";

const SELECTOR = "[data-lariv-llm-chat-toggle]";
let seq = 0;

function findToggle() {
  return document.querySelector(SELECTOR);
}

async function ensurePanel(btn) {
  const topbar = btn?.closest("lariv-layout-topbar");
  if (!topbar) return null;
  let host = topbar.querySelector('[slot="panels"][data-llm-assistant-panel]');
  if (!host) {
    host = document.createElement("div");
    host.setAttribute("slot", "panels");
    host.setAttribute("data-llm-assistant-panel", "");
    host.style.cssText = "display:flex;flex-direction:column;height:100%;overflow:hidden;";
    topbar.appendChild(host);
  }
  if (!host.dataset.loaded) {
    const panelUrl = btn.getAttribute("data-panel-url") || btn.getAttribute("panel-url");
    if (!panelUrl) return host;
    host.dataset.loaded = "loading";
    try {
      const frag = await fetchFragment(panelUrl, { credentials: "same-origin", cache: "no-store" });
      if (frag && frag.status >= 200 && frag.status < 300) {
        host.replaceChildren(...frag.nodes);
        host.dataset.loaded = "1";
        wirePanel(host);
      } else {
        delete host.dataset.loaded;
      }
    } catch (_) {
      delete host.dataset.loaded;
    }
  }
  return host;
}

function wirePanel(host) {
  const newBtn = host.querySelector("[data-llm-new-chat]");
  if (newBtn) {
    newBtn.addEventListener("click", () => {
      const panel = host.querySelector("[data-llm-sidebar-panel]");
      const draftUrl = panel ? panel.getAttribute("data-draft-url") : "";
      if (draftUrl) loadSessionUrl(host, draftUrl, "New Chat");
    });
  }
  const refreshBtn = host.querySelector("[data-llm-refresh-cache]");
  if (refreshBtn) {
    refreshBtn.addEventListener("click", async () => {
      const url = refreshBtn.getAttribute("data-refresh-url") || "";
      if (!url || refreshBtn.disabled) return;
      refreshBtn.disabled = true;
      refreshBtn.style.opacity = "0.5";
      try {
        await fetch(url, { method: "POST", credentials: "same-origin" });
      } finally {
        refreshBtn.disabled = false;
        refreshBtn.style.opacity = "";
      }
    });
  }
  wireChatSlots(host);
}

function wireChatSlots(root) {
  const chat = root.querySelector("lariv-chat");
  if (!chat || chat.dataset.llmWired) return;
  chat.dataset.llmWired = "1";

  const attachBtn = chat.querySelector("[data-attach]");
  const fileInput = chat.querySelector("[data-file-input]");
  if (attachBtn && fileInput) {
    attachBtn.addEventListener("click", () => fileInput.click());
    fileInput.addEventListener("change", async () => {
      const uploadUrl = fileInput.getAttribute("data-upload-url") || "";
      if (!fileInput.files.length || !uploadUrl) return;
      for (const f of fileInput.files) {
        const fd = new FormData();
        fd.append("file", f);
        const res = await fetch(uploadUrl, { method: "POST", body: fd });
        if (res.ok) {
          const info = await res.json();
          if (typeof chat.addAttachment === "function") {
            chat.addAttachment(info);
          }
        }
      }
      fileInput.value = "";
    });
  }

  const vnodeTarget = chat.querySelector("[data-vnode-target]");
  const vnodePicker = chat.querySelector("[data-vnode-picker]");
  if (vnodeTarget && vnodePicker) {
    const uid = `llm-vnode-picker-target-${++seq}`;
    vnodeTarget.id = uid;
    const baseHref = (vnodePicker.getAttribute("href") || "/dashboard/filesystem/file-select").split("?")[0];
    vnodePicker.setAttribute("href", `${baseHref}?for=${encodeURIComponent(uid)}`);
    vnodeTarget.addEventListener("lariv-select", (e) => {
      const id = Number.parseInt(e.detail?.value ?? vnodeTarget.value, 10);
      if (Number.isFinite(id) && id > 0 && typeof chat.addAttachment === "function") {
        const name = (e.detail?.display || vnodeTarget.getAttribute("display") || "").trim() || `File #${id}`;
        chat.addAttachment({ id, name });
      }
      vnodeTarget.value = "";
      vnodeTarget.removeAttribute("display");
    });
  }
}

async function loadSessionUrl(host, url, title) {
  const container = host.querySelector("#sidebar-chat-container");
  if (!container) return;
  try {
    const frag = await fetchFragment(url, { credentials: "same-origin", cache: "no-store" });
    if (!frag || frag.status < 200 || frag.status >= 300) return;
    container.replaceChildren(...frag.nodes);
    wireChatSlots(container);
    const nameEl = host.querySelector("#session-name-container");
    if (nameEl && title !== undefined) {
      nameEl.textContent = title || "New Chat";
    }
    const exportLink = host.querySelector("[data-llm-export-chat]");
    if (exportLink) {
      const chat = container.querySelector("lariv-chat");
      const exportUrl = chat ? (chat.getAttribute("data-export-url") || "") : "";
      if (exportUrl) {
        exportLink.setAttribute("href", exportUrl);
        exportLink.style.display = "inline-flex";
      } else {
        exportLink.removeAttribute("href");
        exportLink.style.display = "none";
      }
    }
  } catch (_) {}
}

async function toggleDrawer(btn) {
  const topbar = btn?.closest("lariv-layout-topbar");
  if (!topbar) return;
  await ensurePanel(btn);
  if (typeof topbar.toggleRight === "function") {
    topbar.toggleRight();
  } else {
    topbar.toggleAttribute("data-show-right");
  }
}

async function openDrawer(btn, sessionId, sessionTitle) {
  const topbar = btn?.closest("lariv-layout-topbar");
  if (!topbar) return;
  topbar.setAttribute("data-show-right", "");
  localStorage.setItem("lariv-right-sidebar-open", "true");
  const host = await ensurePanel(btn);
  if (!host) return;
  if (sessionId) {
    const panel = host.querySelector("[data-llm-sidebar-panel]");
    const prefix = panel ? panel.getAttribute("data-sidebar-prefix") : "";
    if (prefix) {
      await loadSessionUrl(host, prefix + String(sessionId), sessionTitle);
    }
  }
}

function restoreIfOpen() {
  if (localStorage.getItem("lariv-right-sidebar-open") === "true") {
    const btn = findToggle();
    if (btn) ensurePanel(btn);
  }
}

if (typeof document !== "undefined" && !globalThis.__larivLLMChatToggleWired) {
  globalThis.__larivLLMChatToggleWired = true;

  document.addEventListener("click", (ev) => {
    const toggle = ev.target?.closest?.(SELECTOR);
    if (toggle) {
      toggleDrawer(toggle);
      return;
    }
    const row = ev.target?.closest?.("lariv-table-row[data-session-id]");
    if (!row) return;
    const id = parseInt(row.getAttribute("data-session-id") || "0", 10);
    const title = row.getAttribute("data-session-title") || "";
    if (id > 0) {
      ev.preventDefault();
      openDrawer(findToggle(), id, title);
    }
  });

  window.addEventListener("llm-assistant-open-sidebar", (ev) => {
    const detail = (ev && ev.detail) || {};
    openDrawer(findToggle(), detail.sessionId, detail.sessionTitle);
  });

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", restoreIfOpen, { once: true });
  } else {
    restoreIfOpen();
  }
}
