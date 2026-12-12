export class LarivDocumentPreviewTab extends HTMLElement {
  #editor = null;
  #listenTarget = null;
  #iframe = null;
  #statusEl = null;
  #reqSeq = 0;
  #debounceTimer = null;
  #hasLoaded = false;
  #pendingScroll = null;
  #cleanupScrollRestore = null;

  #onTabChange = (e) => {
    const key = this.getAttribute("data-tab") || "preview";
    if (e?.detail?.mode === key) {
      void this.#refresh(e.detail.value);
    }
  };

  #onInput = () => {
    this.#scheduleRefresh();
  };

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount === 0) {
      this.shadowRoot.innerHTML = `<style>
:host {
  display: flex;
  flex-direction: column;
  width: 100%;
  min-height: 24rem;
}
:host([hidden]) { display: none; }
:host([slot="preview"]) {
  min-height: 0;
  height: 100%;
}
.status {
  padding: 0.5rem 0.75rem;
  font-size: 0.875rem;
  color: color-mix(in srgb, var(--lariv-base-content, #18181b) 70%, transparent);
}
.status[hidden] { display: none; }
iframe {
  flex: 1 1 auto;
  width: 100%;
  min-height: 24rem;
  border: 0;
  background: #ffffff;
}
:host([slot="preview"]) iframe {
  min-height: 0;
  height: 100%;
}
</style>
<div class="status" hidden></div>
<iframe sandbox="allow-same-origin allow-scripts"></iframe>`;
      this.#statusEl = this.shadowRoot.querySelector(".status");
      this.#iframe = this.shadowRoot.querySelector("iframe");
      this.#iframe?.addEventListener("load", () => {
        if (!this.#pendingScroll) return;
        const target = this.#pendingScroll;
        this.#pendingScroll = null;
        this.#restoreScroll(target);
      });
    }

    const tabEditor = this.closest("lariv-milkdown-crepe");
    const form = this.closest("lariv-form") || document.getElementById("document-detail-form");
    const layout = this.closest("lariv-document-editor-layout");

    if (tabEditor) {
      this.#editor = tabEditor;
      this.#listenTarget = null;
      this.#editor.addEventListener("lariv-milkdown-tab-change", this.#onTabChange);
      const key = this.getAttribute("data-tab") || "preview";
      if (this.#editor.mode === key) {
        void this.#refresh();
      }
    } else {
      this.#editor = layout?.querySelector("lariv-milkdown-crepe") || form?.querySelector("lariv-milkdown-crepe") || null;
      this.#listenTarget = form || this.#editor;
      this.#listenTarget?.addEventListener("input", this.#onInput);
      this.#listenTarget?.addEventListener("change", this.#onInput);
      this.#listenTarget?.addEventListener("lariv-selection-changed", this.#onInput);
      this.#listenTarget?.addEventListener("lariv-select", this.#onInput);
      void this.#refresh();
    }
  }

  disconnectedCallback() {
    if (this.#debounceTimer !== null) {
      clearTimeout(this.#debounceTimer);
      this.#debounceTimer = null;
    }
    this.#cleanupScrollRestore?.();
    this.#cleanupScrollRestore = null;
    this.#editor?.removeEventListener("lariv-milkdown-tab-change", this.#onTabChange);
    this.#listenTarget?.removeEventListener("input", this.#onInput);
    this.#listenTarget?.removeEventListener("change", this.#onInput);
    this.#listenTarget?.removeEventListener("lariv-selection-changed", this.#onInput);
    this.#listenTarget?.removeEventListener("lariv-select", this.#onInput);
    this.#editor = null;
    this.#listenTarget = null;
  }

  #scheduleRefresh() {
    if (this.#debounceTimer !== null) {
      clearTimeout(this.#debounceTimer);
    }
    this.#debounceTimer = setTimeout(() => {
      this.#debounceTimer = null;
      void this.#refresh();
    }, 300);
  }

  async #refresh(contentOverride) {
    const action = (this.getAttribute("preview-action") || "").trim();
    if (!action || !this.#iframe) return;

    const seq = ++this.#reqSeq;
    const form = this.closest("lariv-form") || document.getElementById("document-detail-form");
    const templateEl = form?.querySelector('[name="template_id"]');
    const docNumberEl = form?.querySelector('[name="document_number"]');
    const nameEl = form?.querySelector('[name="name"]');
    const revNumberEl = form?.querySelector('[name="revision_number"]');
    const issuedDateEl = form?.querySelector('[name="issued_date"]');
    const luaScriptEl = form?.querySelector('[name="lua_script"]');
    const editorVal = typeof this.#editor?.value === "string"
      ? this.#editor.value
      : (this.#editor?.getAttribute("value") ?? "");

    const fd = new FormData();
    fd.append("template_id", typeof templateEl?.value === "string" ? templateEl.value : (templateEl?.getAttribute("value") ?? ""));
    fd.append("document_number", typeof docNumberEl?.value === "string" ? docNumberEl.value : (docNumberEl?.getAttribute("value") ?? ""));
    fd.append("name", typeof nameEl?.value === "string" ? nameEl.value : (nameEl?.getAttribute("value") ?? ""));
    fd.append("revision_number", typeof revNumberEl?.value === "string" ? revNumberEl.value : (revNumberEl?.getAttribute("value") ?? ""));
    fd.append("issued_date", typeof issuedDateEl?.value === "string" ? issuedDateEl.value : (issuedDateEl?.getAttribute("value") ?? ""));
    fd.append("lua_script", typeof luaScriptEl?.value === "string" ? luaScriptEl.value : (luaScriptEl?.getAttribute("value") ?? ""));
    fd.append("content", typeof contentOverride === "string" ? contentOverride : editorVal);

    if (this.#statusEl && !this.#hasLoaded) {
      this.#statusEl.textContent = "Loading preview...";
      this.#statusEl.hidden = false;
    }

    try {
      const res = await fetch(action, {
        method: "POST",
        body: fd,
        credentials: "same-origin",
      });
      const text = await res.text();
      if (seq !== this.#reqSeq) return;
      if (!res.ok) {
        if (this.#statusEl) {
          this.#statusEl.textContent = text || "Failed to render preview.";
          this.#statusEl.hidden = false;
        }
        return;
      }
      this.#cleanupScrollRestore?.();
      this.#cleanupScrollRestore = null;
      const win = this.#iframe.contentWindow;
      if (this.#hasLoaded && win) {
        this.#pendingScroll = { left: win.scrollX, top: win.scrollY };
      } else {
        this.#pendingScroll = null;
      }
      this.#hasLoaded = true;
      if (this.#statusEl) {
        this.#statusEl.hidden = true;
      }
      this.#iframe.srcdoc = text;
    } catch {
      if (seq !== this.#reqSeq) return;
      if (this.#statusEl) {
        this.#statusEl.textContent = "Failed to render preview.";
        this.#statusEl.hidden = false;
      }
    }
  }

  #restoreScroll(target) {
    this.#cleanupScrollRestore?.();
    this.#cleanupScrollRestore = null;

    const win = this.#iframe?.contentWindow;
    const doc = this.#iframe?.contentDocument;
    if (!win || !doc) return;

    const apply = () => {
      win.scrollTo({ left: target.left, top: target.top, behavior: "instant" });
      return Math.abs(win.scrollY - target.top) <= 1 && Math.abs(win.scrollX - target.left) <= 1;
    };

    if (apply()) return;

    let observer = null;
    let timer = null;
    const stop = () => {
      observer?.disconnect();
      observer = null;
      if (timer !== null) {
        clearTimeout(timer);
        timer = null;
      }
      win.removeEventListener("wheel", stop);
      win.removeEventListener("touchstart", stop);
      win.removeEventListener("keydown", stop);
      if (this.#cleanupScrollRestore === stop) {
        this.#cleanupScrollRestore = null;
      }
    };
    this.#cleanupScrollRestore = stop;

    win.addEventListener("wheel", stop, { passive: true, once: true });
    win.addEventListener("touchstart", stop, { passive: true, once: true });
    win.addEventListener("keydown", stop, { passive: true, once: true });

    if (typeof ResizeObserver === "function") {
      observer = new ResizeObserver(() => {
        if (apply()) stop();
      });
      if (doc.documentElement) observer.observe(doc.documentElement);
      if (doc.body) observer.observe(doc.body);
    }

    doc.fonts?.ready?.then(() => {
      if (this.#cleanupScrollRestore === stop && apply()) stop();
    });

    requestAnimationFrame(() => {
      if (this.#cleanupScrollRestore === stop && apply()) stop();
    });

    timer = setTimeout(stop, 2000);
  }
}

if (!customElements.get("lariv-document-preview-tab")) {
  customElements.define("lariv-document-preview-tab", LarivDocumentPreviewTab);
}
