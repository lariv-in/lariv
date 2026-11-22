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
:host { display: block; }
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

customElements.define("lariv-client-data", LarivClientData);
