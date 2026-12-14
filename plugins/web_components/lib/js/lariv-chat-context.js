{
  const href = "https://api.fontshare.com/v2/css?f[]=satoshi@400,500,700&display=swap";
  if (!document.querySelector("link[data-lariv-font='satoshi']")) {
    const link = document.createElement("link");
    link.rel = "stylesheet";
    link.href = href;
    link.dataset.larivFont = "satoshi";
    document.head.appendChild(link);
  }
}

class LarivChatContext extends HTMLElement {
  static observedAttributes = ["used", "max", "percent", "variant"];

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
    this._chatTarget = null;
    this._onContext = (e) => {
      if (e?.detail) this.update(e.detail);
    };
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount === 0) {
      this.#renderShadow();
    }
    this.#bindChat();
    this.#syncFromAttributes();
  }

  disconnectedCallback() {
    this.#unbindChat();
  }

  attributeChangedCallback() {
    if (this.shadowRoot.childElementCount > 0) {
      this.#syncFromAttributes();
    }
  }

  #renderShadow() {
    this.shadowRoot.innerHTML = `<style>
:host {
  display: block;
  font-family: Satoshi, sans-serif;
}
:host([hidden]) {
  display: none !important;
}
[part="root"] {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
}
[part="root"][hidden] {
  display: none !important;
}
[part="label"] {
  font-size: 0.75rem;
  opacity: 0.7;
}
[part="progressbar"] {
  height: 0.375rem;
  border-radius: 9999px;
  overflow: hidden;
  background: color-mix(in srgb, var(--lariv-base-content, #18181b) 12%, transparent);
}
:host-context([data-theme="dark"]) [part="progressbar"] {
  background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 12%, transparent);
}
[part="progressbar-fill"] {
  height: 100%;
  width: 0%;
  background: var(--lariv-primary, #422ad5);
  transition: width 150ms ease;
}
</style>
<div part="root" hidden>
  <span part="label"></span>
  <div part="progressbar" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow="0">
    <div part="progressbar-fill"></div>
  </div>
</div>`;
    this._root = this.shadowRoot.querySelector('[part="root"]');
    this._label = this.shadowRoot.querySelector('[part="label"]');
    this._progressbar = this.shadowRoot.querySelector('[part="progressbar"]');
    this._fill = this.shadowRoot.querySelector('[part="progressbar-fill"]');
  }

  #bindChat() {
    this.#unbindChat();
    const forId = this.getAttribute("for");
    const target = forId ? document.getElementById(forId) : this.closest("lariv-chat");
    if (target) {
      this._chatTarget = target;
      target.addEventListener("lariv-chat-context", this._onContext);
    }
  }

  #unbindChat() {
    if (this._chatTarget) {
      this._chatTarget.removeEventListener("lariv-chat-context", this._onContext);
      this._chatTarget = null;
    }
  }

  update(u) {
    if (!u || typeof u.percent !== "number") return;
    if (u.used != null) this.setAttribute("used", String(u.used));
    if (u.max != null) this.setAttribute("max", String(u.max));
    this.setAttribute("percent", String(u.percent));
    if (u.class) this.setAttribute("variant", String(u.class));
    else this.removeAttribute("variant");
  }

  #syncFromAttributes() {
    if (!this._root) return;
    const used = this.getAttribute("used");
    const max = this.getAttribute("max");
    const rawPct = this.getAttribute("percent");
    if (rawPct === null || rawPct === "") {
      this._root.hidden = true;
      return;
    }
    const pctNum = Number(rawPct);
    if (!Number.isFinite(pctNum)) {
      this._root.hidden = true;
      return;
    }
    this._root.hidden = false;
    const pct = Math.max(0, Math.min(100, Math.round(pctNum)));
    if (used !== null && max !== null) {
      this._label.textContent = `Context: ${used} / ${max} (${pct}%)`;
    } else {
      this._label.textContent = `Context: ${pct}%`;
    }
    this._progressbar.setAttribute("aria-valuenow", String(pct));

    const variant = this.getAttribute("variant") || "";
    let color = "var(--lariv-primary, #422ad5)";
    if (variant === "error" || variant === "progress-error") {
      color = "var(--lariv-error, #ef4444)";
    } else if (variant === "warning" || variant === "progress-warning") {
      color = "var(--lariv-warning, #f59e0b)";
    }
    this._fill.style.width = `${pct}%`;
    this._fill.style.background = color;
  }
}

if (!customElements.get("lariv-chat-context")) {
  customElements.define("lariv-chat-context", LarivChatContext);
}
