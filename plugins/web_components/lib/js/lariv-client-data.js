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

class LarivClientData extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
    this.#state = {};
  }

  #state;

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; font-family: Satoshi, sans-serif; }
</style>
<slot name="field"></slot>
<slot></slot>`;
    this.#syncFields();
    this.addEventListener("lariv-state-change", (e) => {
      const { field, value } = e.detail || {};
      if (!field) return;
      this.#state[field] = value;
      this.#notify();
    });
  }

  #syncFields() {
    for (const el of this.querySelectorAll('lariv-state-field[slot="field"], lariv-state-field')) {
      const name = el.getAttribute("name");
      if (!name) continue;
      let value = el.getAttribute("value");
      if (value === "true") value = true;
      else if (value === "false") value = false;
      this.#state[name] = value;
    }
    this.#notify();
  }

  get(field) {
    return this.#state[field];
  }

  set(field, value) {
    this.#state[field] = value;
    this.#notify();
  }

  #notify() {
    this.dispatchEvent(new CustomEvent("lariv-state-updated", {
      bubbles: true,
      detail: { state: { ...this.#state } },
    }));
    for (const child of this.querySelectorAll("lariv-client-if, lariv-client-show, lariv-client-match-if")) {
      child.applyState?.(this.#state);
    }
  }
}

if (!customElements.get("lariv-client-data")) customElements.define("lariv-client-data", LarivClientData);
