import "./lariv-icon.js";

const HOST_STYLE = `
:host {
  display: flex;
  flex-direction: column;
  width: 100%;
  gap: 0.5rem;
  font-family: Satoshi, sans-serif;
}
:host([hidden]) {
  display: none;
}
:host([data-resizing]) {
  user-select: none;
  cursor: col-resize;
}
:host([data-resizing]) ::slotted(*) {
  pointer-events: none;
}
[part="header"] {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.375rem;
  padding: 0.375rem 0.5rem;
  border-radius: 0.375rem;
  border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 15%, transparent);
  background: var(--lariv-base-200, #f2f2f2);
}
:host-context([data-theme="dark"]) [part="header"] {
  border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 18%, transparent);
  background: var(--lariv-base-200, #191e24);
}
[part="header-list"] {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.375rem;
  flex: 1 1 auto;
  min-width: 0;
}
[part="header-item"] {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  padding: 0.1875rem 0.5rem 0.1875rem 0.375rem;
  border-radius: 0.25rem;
  border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 18%, transparent);
  background: var(--lariv-base-100, #ffffff);
  color: var(--lariv-base-content, #18181b);
  font-size: 0.8125rem;
  font-weight: 500;
  line-height: 1.25rem;
  cursor: grab;
  user-select: none;
  touch-action: none;
}
:host-context([data-theme="dark"]) [part="header-item"] {
  border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent);
  background: var(--lariv-base-100, #1d232a);
  color: var(--lariv-base-content, #a6adbb);
}
[part="header-item"][data-enabled="false"] {
  opacity: 0.55;
  background: transparent;
}
[part="header-item"][data-dragging] {
  opacity: 0.45;
}
[part="grip"] {
  display: inline-flex;
  align-items: center;
  opacity: 0.55;
}
[part="grip"] lariv-icon {
  width: 0.875rem;
  height: 0.875rem;
}
[part="toggle"] {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  padding: 0;
  margin: 0;
  cursor: pointer;
}
[part="toggle-dot"] {
  width: 0.5rem;
  height: 0.5rem;
  border-radius: 9999px;
  background: var(--lariv-primary, #422ad5);
  flex: none;
}
[part="header-item"][data-enabled="false"] [part="toggle-dot"] {
  background: color-mix(in srgb, var(--lariv-base-content, #18181b) 30%, transparent);
}
:host-context([data-theme="dark"]) [part="header-item"][data-enabled="false"] [part="toggle-dot"] {
  background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 30%, transparent);
}
[part="reset"] {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 0.25rem 0.5rem;
  border: 0;
  border-radius: 0.25rem;
  background: transparent;
  color: inherit;
  font: inherit;
  font-size: 0.75rem;
  opacity: 0.7;
  cursor: pointer;
}
[part="reset"]:hover {
  opacity: 1;
  background: color-mix(in srgb, var(--lariv-base-content, #18181b) 8%, transparent);
}
:host-context([data-theme="dark"]) [part="reset"]:hover {
  background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 10%, transparent);
}
[part="panes"] {
  display: flex;
  flex-direction: row;
  align-items: stretch;
  width: 100%;
  min-width: 0;
}
[part="pane"] {
  min-width: 120px;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: auto;
}
[part="resizer"] {
  flex: 0 0 0.75rem;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: col-resize;
  touch-action: none;
  position: relative;
}
[part="resizer"]::after {
  content: "";
  width: 2px;
  height: 100%;
  min-height: 2rem;
  border-radius: 9999px;
  background: color-mix(in srgb, var(--lariv-base-content, #18181b) 15%, transparent);
  transition: background 0.12s ease, width 0.12s ease;
}
:host-context([data-theme="dark"]) [part="resizer"]::after {
  background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent);
}
[part="resizer"]:hover::after,
[part="resizer"]:focus-visible::after,
[part="resizer"][data-active]::after {
  width: 4px;
  background: var(--lariv-primary, #422ad5);
}
@media (max-width: 767px) {
  [part="panes"] {
    flex-direction: column;
    gap: 0.75rem;
  }
  [part="pane"] {
    flex: 0 0 auto !important;
    min-width: 0;
    width: 100%;
  }
  [part="resizer"] {
    display: none;
  }
}
`;

export class LarivWindowPanes extends HTMLElement {
  static observedAttributes = ["storage-key"];

  #headerListEl = null;
  #panesEl = null;
  #resetBtn = null;
  #observer = null;
  #panes = [];
  #order = [];
  #enabled = {};
  #sizes = {};

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
    this.shadowRoot.innerHTML = `<style>${HOST_STYLE}</style>
<div part="header">
  <div part="header-list" role="list"></div>
  <button type="button" part="reset" title="Reset panes">Reset</button>
</div>
<div part="panes"></div>`;
    this.#headerListEl = this.shadowRoot.querySelector('[part="header-list"]');
    this.#panesEl = this.shadowRoot.querySelector('[part="panes"]');
    this.#resetBtn = this.shadowRoot.querySelector('[part="reset"]');
    this.#resetBtn?.addEventListener("click", () => this.#reset());
  }

  connectedCallback() {
    this.#observer = new MutationObserver(() => this.#refreshFromDOM());
    this.#observer.observe(this, { childList: true });
    this.#refreshFromDOM();
  }

  disconnectedCallback() {
    this.#observer?.disconnect();
    this.#observer = null;
  }

  attributeChangedCallback(name, oldVal, newVal) {
    if (name === "storage-key" && oldVal !== newVal && this.isConnected) {
      this.#refreshFromDOM();
    }
  }

  get order() {
    return [...this.#order];
  }

  get enabledPanes() {
    return this.#order.filter((k) => this.#enabled[k] !== false);
  }

  #storageKey() {
    const explicit = (this.getAttribute("storage-key") || this.getAttribute("id") || "").trim();
    const base = explicit || `${window.location.pathname}:${this.#panes.map((p) => p.key).join(",")}`;
    return `lariv-window-panes:${base}`;
  }

  #collectPanes() {
    const children = [...this.children];
    const seen = new Set();
    return children.map((el, idx) => {
      let key = (el.getAttribute("data-pane") || el.getAttribute("id") || `pane-${idx}`).trim();
      while (seen.has(key)) key = `${key}-${idx}`;
      seen.add(key);
      const label = (el.getAttribute("data-label") || key).trim();
      const defaultEnabled = el.getAttribute("data-enabled") !== "false";
      const slotName = `pane-${key}`;
      if (el.getAttribute("slot") !== slotName) {
        el.setAttribute("slot", slotName);
      }
      return { key, label, defaultEnabled, slotName, el };
    });
  }

  #refreshFromDOM() {
    this.#panes = this.#collectPanes();
    this.#restore();
    this.#render();
  }

  #restore() {
    const validKeys = new Set(this.#panes.map((p) => p.key));
    const defaultsEnabled = {};
    for (const p of this.#panes) {
      defaultsEnabled[p.key] = p.defaultEnabled;
    }

    let saved = null;
    try {
      const raw = localStorage.getItem(this.#storageKey());
      if (raw) saved = JSON.parse(raw);
    } catch {
      saved = null;
    }

    const order = [];
    const seen = new Set();
    if (Array.isArray(saved?.order)) {
      for (const k of saved.order) {
        if (typeof k === "string" && validKeys.has(k) && !seen.has(k)) {
          order.push(k);
          seen.add(k);
        }
      }
    }
    for (const p of this.#panes) {
      if (!seen.has(p.key)) {
        order.push(p.key);
        seen.add(p.key);
      }
    }

    const enabled = {};
    for (const p of this.#panes) {
      if (saved?.enabled && typeof saved.enabled[p.key] === "boolean") {
        enabled[p.key] = saved.enabled[p.key];
      } else {
        enabled[p.key] = defaultsEnabled[p.key];
      }
    }

    const sizes = {};
    for (const p of this.#panes) {
      const w = Number(saved?.sizes?.[p.key]);
      sizes[p.key] = Number.isFinite(w) && w > 0 ? w : 1;
    }

    this.#order = order;
    this.#enabled = enabled;
    this.#sizes = sizes;
  }

  #save() {
    try {
      localStorage.setItem(
        this.#storageKey(),
        JSON.stringify({
          order: this.#order,
          enabled: this.#enabled,
          sizes: this.#sizes,
        }),
      );
    } catch {
      // Ignore storage quota or private-mode errors.
    }
  }

  #emitChange() {
    this.dispatchEvent(
      new CustomEvent("change", {
        bubbles: true,
        composed: true,
        detail: {
          order: [...this.#order],
          enabled: { ...this.#enabled },
          sizes: { ...this.#sizes },
        },
      }),
    );
  }

  #reset() {
    try {
      localStorage.removeItem(this.#storageKey());
    } catch {
      // Ignore.
    }
    this.#order = this.#panes.map((p) => p.key);
    this.#enabled = {};
    this.#sizes = {};
    for (const p of this.#panes) {
      this.#enabled[p.key] = p.defaultEnabled;
      this.#sizes[p.key] = 1;
    }
    this.#render();
    this.#emitChange();
  }

  #render() {
    const byKey = new Map(this.#panes.map((p) => [p.key, p]));
    this.#renderHeader(byKey);
    this.#renderPanes(byKey);
  }

  #renderHeader(byKey) {
    if (!this.#headerListEl) return;
    this.#headerListEl.replaceChildren();

    for (const key of this.#order) {
      const pane = byKey.get(key);
      if (!pane) continue;
      const isEnabled = this.#enabled[key] !== false;

      const item = document.createElement("div");
      item.setAttribute("part", "header-item");
      item.setAttribute("role", "listitem");
      item.setAttribute("data-pane-key", key);
      item.setAttribute("data-enabled", isEnabled ? "true" : "false");

      const grip = document.createElement("span");
      grip.setAttribute("part", "grip");
      grip.setAttribute("aria-hidden", "true");
      grip.innerHTML = `<lariv-icon name="grip-vertical"></lariv-icon>`;

      const toggle = document.createElement("button");
      toggle.type = "button";
      toggle.setAttribute("part", "toggle");
      toggle.setAttribute("aria-pressed", isEnabled ? "true" : "false");
      toggle.title = isEnabled ? `Hide ${pane.label}` : `Show ${pane.label}`;

      const dot = document.createElement("span");
      dot.setAttribute("part", "toggle-dot");
      dot.setAttribute("aria-hidden", "true");

      const label = document.createElement("span");
      label.textContent = pane.label;

      toggle.append(dot, label);
      toggle.addEventListener("click", (e) => {
        e.stopPropagation();
        this.#enabled[key] = !isEnabled;
        this.#save();
        this.#render();
        this.#emitChange();
      });
      toggle.addEventListener("keydown", (e) => {
        if (e.key === "ArrowLeft") {
          e.preventDefault();
          this.#moveOrder(key, -1);
          this.#headerListEl?.querySelector(`[data-pane-key="${CSS.escape(key)}"] [part="toggle"]`)?.focus();
        } else if (e.key === "ArrowRight") {
          e.preventDefault();
          this.#moveOrder(key, 1);
          this.#headerListEl?.querySelector(`[data-pane-key="${CSS.escape(key)}"] [part="toggle"]`)?.focus();
        }
      });

      this.#attachHeaderDrag(item, key);

      item.append(grip, toggle);
      this.#headerListEl.appendChild(item);
    }
  }

  #attachHeaderDrag(item, key) {
    item.addEventListener("pointerdown", (e) => {
      if (e.pointerType === "mouse" && e.button !== 0) return;
      const list = this.#headerListEl;
      if (!list) return;
      const startX = e.clientX;
      const startY = e.clientY;
      let dragging = false;

      const onMove = (ev) => {
        if (!dragging) {
          if (Math.hypot(ev.clientX - startX, ev.clientY - startY) < 6) return;
          dragging = true;
          item.setAttribute("data-dragging", "");
          try {
            list.setPointerCapture(ev.pointerId);
          } catch {
            // Ignore.
          }
        }
        const siblings = [...list.querySelectorAll("[part='header-item']")];
        const fromIdx = this.#order.indexOf(key);
        for (const target of siblings) {
          if (target === item) continue;
          const rect = target.getBoundingClientRect();
          if (ev.clientY >= rect.top && ev.clientY <= rect.bottom && ev.clientX >= rect.left && ev.clientX <= rect.right) {
            const targetKey = target.getAttribute("data-pane-key");
            const toIdx = targetKey ? this.#order.indexOf(targetKey) : -1;
            if (targetKey && fromIdx >= 0 && toIdx >= 0) {
              const mid = rect.left + rect.width / 2;
              const movingRight = fromIdx < toIdx;
              if (movingRight && ev.clientX >= mid) {
                this.#reorderKey(key, targetKey, true);
              } else if (!movingRight && ev.clientX <= mid) {
                this.#reorderKey(key, targetKey, false);
              }
            }
            break;
          }
        }
      };

      const onUp = (ev) => {
        list.removeEventListener("pointermove", onMove);
        list.removeEventListener("pointerup", onUp);
        list.removeEventListener("pointercancel", onUp);
        try {
          if (list.hasPointerCapture(ev.pointerId)) {
            list.releasePointerCapture(ev.pointerId);
          }
        } catch {
          // Ignore.
        }
        if (!dragging) return;
        item.removeAttribute("data-dragging");
        const stopClick = (clickEv) => {
          clickEv.preventDefault();
          clickEv.stopPropagation();
        };
        item.addEventListener("click", stopClick, { capture: true, once: true });
        setTimeout(() => item.removeEventListener("click", stopClick, { capture: true }), 0);
        this.#save();
        this.#render();
        this.#emitChange();
      };

      list.addEventListener("pointermove", onMove);
      list.addEventListener("pointerup", onUp);
      list.addEventListener("pointercancel", onUp);
    });
  }

  #moveOrder(key, delta) {
    const idx = this.#order.indexOf(key);
    const nextIdx = idx + delta;
    if (idx < 0 || nextIdx < 0 || nextIdx >= this.#order.length) return;
    const updated = [...this.#order];
    updated.splice(idx, 1);
    updated.splice(nextIdx, 0, key);
    this.#order = updated;
    this.#save();
    this.#render();
    this.#emitChange();
  }

  #reorderKey(draggedKey, targetKey, after) {
    const fromIdx = this.#order.indexOf(draggedKey);
    const toIdx = this.#order.indexOf(targetKey);
    if (fromIdx < 0 || toIdx < 0 || fromIdx === toIdx) return;

    const updated = [...this.#order];
    updated.splice(fromIdx, 1);
    let insertIdx = updated.indexOf(targetKey);
    if (after) insertIdx += 1;
    updated.splice(insertIdx, 0, draggedKey);

    if (updated.every((k, i) => k === this.#order[i])) return;
    this.#order = updated;

    const draggedEl = this.#headerListEl?.querySelector(`[data-pane-key="${CSS.escape(draggedKey)}"]`);
    const targetEl = this.#headerListEl?.querySelector(`[data-pane-key="${CSS.escape(targetKey)}"]`);
    if (draggedEl && targetEl && this.#headerListEl) {
      this.#headerListEl.insertBefore(draggedEl, after ? targetEl.nextElementSibling : targetEl);
    }
    this.#renderPanes(new Map(this.#panes.map((p) => [p.key, p])));
  }

  #renderPanes(byKey) {
    if (!this.#panesEl) return;
    this.#panesEl.replaceChildren();

    const activeKeys = this.enabledPanes;
    const paneEls = [];

    for (let i = 0; i < activeKeys.length; i++) {
      const key = activeKeys[i];
      const pane = byKey.get(key);
      if (!pane) continue;

      const wrap = document.createElement("div");
      wrap.setAttribute("part", "pane");
      wrap.setAttribute("data-pane-key", key);
      const weight = this.#sizes[key] > 0 ? this.#sizes[key] : 1;
      wrap.style.flex = `${weight} 1 0`;

      const slot = document.createElement("slot");
      slot.name = pane.slotName;
      wrap.appendChild(slot);
      this.#panesEl.appendChild(wrap);
      paneEls.push({ key, wrap });

      if (i < activeKeys.length - 1) {
        const resizer = document.createElement("div");
        resizer.setAttribute("part", "resizer");
        resizer.setAttribute("role", "separator");
        resizer.setAttribute("aria-orientation", "vertical");
        resizer.setAttribute("tabindex", "0");
        resizer.setAttribute("aria-label", `Resize ${pane.label}`);
        this.#attachResizer(resizer, i, paneEls, activeKeys);
        this.#panesEl.appendChild(resizer);
      }
    }
  }

  #attachResizer(resizer, leftIdx, paneEls, activeKeys) {
    const rightIdx = leftIdx + 1;

    resizer.addEventListener("pointerdown", (e) => {
      const leftEntry = paneEls[leftIdx];
      const rightEntry = paneEls[rightIdx];
      if (!leftEntry || !rightEntry) return;
      e.preventDefault();
      resizer.setPointerCapture(e.pointerId);
      resizer.setAttribute("data-active", "");
      this.setAttribute("data-resizing", "");

      const startX = e.clientX;
      const leftStartW = leftEntry.wrap.getBoundingClientRect().width;
      const rightStartW = rightEntry.wrap.getBoundingClientRect().width;
      const totalPairPx = leftStartW + rightStartW;
      const leftStartWeight = this.#sizes[leftEntry.key] > 0 ? this.#sizes[leftEntry.key] : 1;
      const rightStartWeight = this.#sizes[rightEntry.key] > 0 ? this.#sizes[rightEntry.key] : 1;
      const totalPairWeight = leftStartWeight + rightStartWeight;
      const minPx = 120;

      const onMove = (ev) => {
        if (totalPairPx <= 0) return;
        const dx = ev.clientX - startX;
        const clampedLeft = Math.max(minPx, Math.min(totalPairPx - minPx, leftStartW + dx));
        const ratio = clampedLeft / totalPairPx;
        const nextLeftWeight = Math.max(0.05, totalPairWeight * ratio);
        const nextRightWeight = Math.max(0.05, totalPairWeight - nextLeftWeight);
        this.#sizes[leftEntry.key] = nextLeftWeight;
        this.#sizes[rightEntry.key] = nextRightWeight;
        leftEntry.wrap.style.flex = `${nextLeftWeight} 1 0`;
        rightEntry.wrap.style.flex = `${nextRightWeight} 1 0`;
      };

      const onUp = (ev) => {
        resizer.removeEventListener("pointermove", onMove);
        resizer.removeEventListener("pointerup", onUp);
        resizer.removeEventListener("pointercancel", onUp);
        try {
          if (resizer.hasPointerCapture(ev.pointerId)) {
            resizer.releasePointerCapture(ev.pointerId);
          }
        } catch {
          // Ignore.
        }
        resizer.removeAttribute("data-active");
        this.removeAttribute("data-resizing");
        this.#save();
        this.#emitChange();
      };

      resizer.addEventListener("pointermove", onMove);
      resizer.addEventListener("pointerup", onUp);
      resizer.addEventListener("pointercancel", onUp);
    });

    resizer.addEventListener("keydown", (e) => {
      if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
      e.preventDefault();
      const leftKey = activeKeys[leftIdx];
      const rightKey = activeKeys[rightIdx];
      if (!leftKey || !rightKey) return;
      const leftW = this.#sizes[leftKey] > 0 ? this.#sizes[leftKey] : 1;
      const rightW = this.#sizes[rightKey] > 0 ? this.#sizes[rightKey] : 1;
      const step = (leftW + rightW) * 0.05;
      const delta = e.key === "ArrowRight" ? step : -step;
      const nextLeft = Math.max(0.1, leftW + delta);
      const nextRight = Math.max(0.1, rightW - delta);
      this.#sizes[leftKey] = nextLeft;
      this.#sizes[rightKey] = nextRight;
      paneEls[leftIdx].wrap.style.flex = `${nextLeft} 1 0`;
      paneEls[rightIdx].wrap.style.flex = `${nextRight} 1 0`;
      this.#save();
      this.#emitChange();
    });
  }
}

if (!customElements.get("lariv-window-panes")) {
  customElements.define("lariv-window-panes", LarivWindowPanes);
}
