export class LarivDocumentDirtyForm extends HTMLElement {
  #debounceTimer = null;
  #maxWaitTimer = null;
  #inFlight = false;
  #queued = false;

  #onChange = (e) => {
    const dirty = this.#sync();
    if (e && (e.type === "input" || e.type === "change" || e.type === "lariv-selection-changed" || e.type === "lariv-select")) {
      if (dirty) {
        this.#setStatus("Unsaved changes");
        this.#scheduleAutosave();
      } else {
        this.#clearTimers();
      }
    }
  };

  #onSubmitting = () => {
    this.#clearTimers();
    this.#queued = false;
  };

  #onVisibilityChange = () => {
    if (document.visibilityState === "hidden") {
      this.#flushOnExit();
    }
  };

  #onPageHide = () => {
    this.#flushOnExit();
  };

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount === 0) {
      this.shadowRoot.innerHTML = `<style>:host { display: block; }</style><slot></slot>`;
      this.shadowRoot.querySelector("slot")?.addEventListener("slotchange", (e) => {
        this.#captureSavedValues();
        this.#onChange(e);
      });
    }
    this.addEventListener("input", this.#onChange);
    this.addEventListener("change", this.#onChange);
    this.addEventListener("lariv-selection-changed", this.#onChange);
    this.addEventListener("lariv-select", this.#onChange);
    this.addEventListener("lariv-form-submitting", this.#onSubmitting);
    document.addEventListener("visibilitychange", this.#onVisibilityChange);
    window.addEventListener("pagehide", this.#onPageHide);
    queueMicrotask(() => {
      this.#captureSavedValues();
      this.#sync();
    });
  }

  disconnectedCallback() {
    this.#clearTimers();
    this.removeEventListener("input", this.#onChange);
    this.removeEventListener("change", this.#onChange);
    this.removeEventListener("lariv-selection-changed", this.#onChange);
    this.removeEventListener("lariv-select", this.#onChange);
    this.removeEventListener("lariv-form-submitting", this.#onSubmitting);
    document.removeEventListener("visibilitychange", this.#onVisibilityChange);
    window.removeEventListener("pagehide", this.#onPageHide);
  }

  #autosaveAction() {
    return (this.getAttribute("autosave-action") || "").trim();
  }

  #debounceMs() {
    const raw = Number(this.getAttribute("debounce-ms"));
    return Number.isFinite(raw) && raw >= 200 ? raw : 1500;
  }

  #editableFields() {
    return Array.from(this.querySelectorAll("[name]")).filter(
      (el) => !el.hasAttribute("hidden") && el.getAttribute("name") !== "expected_updated_at"
    );
  }

  #fieldValueString(el) {
    if (Array.isArray(el.value)) {
      return el.value.map((v) => String(v)).sort().join(",");
    }
    if (typeof el.value === "string") {
      return el.value;
    }
    return el.getAttribute("value") ?? "";
  }

  #captureSavedValues() {
    for (const el of this.#editableFields()) {
      if (!el.hasAttribute("data-saved-value")) {
        el.setAttribute("data-saved-value", this.#fieldValueString(el));
      }
    }
  }

  #isDirty() {
    for (const el of this.#editableFields()) {
      const saved = el.hasAttribute("data-saved-value")
        ? (el.getAttribute("data-saved-value") ?? "")
        : (el.getAttribute("value") ?? "");
      const current = this.#fieldValueString(el);
      if (current !== saved) {
        return true;
      }
    }
    return false;
  }

  #sync() {
    const saveBtn = this.querySelector("lariv-button-submit");
    const dirty = this.#isDirty();
    if (saveBtn) {
      if (dirty) {
        saveBtn.removeAttribute("disabled");
      } else {
        saveBtn.setAttribute("disabled", "");
      }
    }
    return dirty;
  }

  #setStatus(text, isError = false) {
    const el = this.querySelector("[data-autosave-status]");
    if (!el) return;
    el.textContent = text;
    if (isError) {
      el.style.color = "var(--lariv-error, #f87272)";
      el.style.opacity = "1";
    } else {
      el.style.color = "";
      el.style.opacity = "0.75";
    }
  }

  #clearTimers() {
    if (this.#debounceTimer !== null) {
      clearTimeout(this.#debounceTimer);
      this.#debounceTimer = null;
    }
    if (this.#maxWaitTimer !== null) {
      clearTimeout(this.#maxWaitTimer);
      this.#maxWaitTimer = null;
    }
  }

  #scheduleAutosave() {
    if (!this.#autosaveAction()) return;
    if (this.#debounceTimer !== null) {
      clearTimeout(this.#debounceTimer);
    }
    this.#debounceTimer = setTimeout(() => {
      this.#clearTimers();
      void this.#runAutosave(false);
    }, this.#debounceMs());

    if (this.#maxWaitTimer === null) {
      this.#maxWaitTimer = setTimeout(() => {
        this.#clearTimers();
        void this.#runAutosave(false);
      }, 15000);
    }
  }

  #flushOnExit() {
    if (!this.#autosaveAction() || this.#inFlight || !this.#isDirty()) return;
    this.#clearTimers();
    void this.#runAutosave(true);
  }

  async #runAutosave(keepalive) {
    const action = this.#autosaveAction();
    if (!action) return;
    if (this.#inFlight) {
      this.#queued = true;
      return;
    }
    if (!this.#isDirty()) {
      this.#sync();
      return;
    }

    const fd = new FormData();
    for (const el of this.querySelectorAll("[name]")) {
      const name = el.getAttribute("name");
      if (!name) continue;
      if (Array.isArray(el.value)) {
        for (const item of el.value) {
          fd.append(name, String(item));
        }
      } else {
        const val = typeof el.value === "string" ? el.value : (el.getAttribute("value") ?? "");
        fd.append(name, val);
      }
    }

    this.#inFlight = true;
    this.#setStatus("Saving...");
    try {
      const res = await fetch(action, {
        method: "POST",
        body: fd,
        credentials: "same-origin",
        keepalive,
      });
      let data = null;
      try {
        data = await res.json();
      } catch {
        data = null;
      }
      if (!res.ok || !data?.ok) {
        const msg = data?.error ? `Autosave failed: ${data.error}` : "Autosave failed";
        this.#setStatus(msg, true);
        return;
      }

      const savedMap = {
        template_id: data.template_id ?? "",
        document_number: data.document_number ?? "",
        name: data.name ?? "",
        revision_number: data.revision_number ?? "",
        issued_date: data.issued_date ?? "",
        content: data.content ?? "",
        lua_script: data.lua_script ?? "",
        tags: data.tags ?? "",
      };
      for (const el of this.#editableFields()) {
        const name = el.getAttribute("name");
        if (name && Object.prototype.hasOwnProperty.call(savedMap, name)) {
          el.setAttribute("data-saved-value", savedMap[name]);
        }
      }
      const expectedEl = this.querySelector('[name="expected_updated_at"]');
      if (expectedEl && typeof data.updated_at === "string") {
        expectedEl.setAttribute("value", data.updated_at);
        if (typeof expectedEl.value === "string") {
          expectedEl.value = data.updated_at;
        }
      }

      const header = this.querySelector("lariv-detail-header");
      const titleEl = header?.shadowRoot?.querySelector('[part="title"]');
      if (titleEl && typeof data.document_number === "string") {
        titleEl.textContent = data.document_number;
      }

      this.#sync();
      this.#setStatus(`Saved at ${new Date().toLocaleTimeString()}`);
    } catch {
      this.#setStatus("Autosave failed", true);
    } finally {
      this.#inFlight = false;
      if (this.#queued) {
        this.#queued = false;
        if (this.#isDirty()) {
          this.#scheduleAutosave();
        }
      }
    }
  }
}

if (!customElements.get("lariv-document-dirty-form")) {
  customElements.define("lariv-document-dirty-form", LarivDocumentDirtyForm);
}
