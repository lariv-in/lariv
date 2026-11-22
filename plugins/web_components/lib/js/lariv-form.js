import { fetchFragment } from "./lariv-runtime.js";

class LarivForm extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; }
form[part="form"] { display: flex; flex-direction: column; gap: 0.5rem; }
[part="title"] { font-size: 1.25rem; font-weight: 600; }
[part="subtitle"] { font-size: 0.875rem; opacity: 0.7; }
[part="error"] { color: #b91c1c; font-size: 0.875rem; }
:host-context([data-theme="dark"]) [part="error"] { color: #fca5a5; }
</style>
<form part="form">
  <div part="heading">
    <div part="title"></div>
    <div part="subtitle"></div>
  </div>
  <slot name="inputs"></slot>
  <div part="error" hidden></div>
  <slot name="actions"></slot>
</form>`;

    const form = this.shadowRoot.querySelector('[part="form"]');
    this.shadowRoot.querySelector('[part="title"]').textContent = this.getAttribute("title") || "";
    this.shadowRoot.querySelector('[part="subtitle"]').textContent = this.getAttribute("subtitle") || "";
    if (this.hasAttribute("action")) form.setAttribute("action", this.getAttribute("action"));
    form.addEventListener("submit", (e) => this.#onSubmit(e));
  }

  #collectFormData() {
    const fd = new FormData();
    const walk = (root) => {
      for (const el of root.querySelectorAll("*")) {
        if (el.constructor.formAssociated && typeof el.value !== "undefined") {
          const name = el.getAttribute("name");
          if (!name) continue;
          if (el.files && el.files.length) {
            for (const f of el.files) fd.append(name, f);
          } else if (el.internals_ && el.shadowRoot) {
            const control = el.shadowRoot.querySelector('[part="control"]');
            if (control?.type === "checkbox" && !control.checked) continue;
            fd.append(name, el.value);
          } else {
            fd.append(name, el.value);
          }
        }
      }
    };
    walk(this);
    return fd;
  }

  async #onSubmit(e) {
    e.preventDefault();
    if (this.dataset.larivPostPending) return;
    this.dataset.larivPostPending = "1";
    try {
      const method = (this.getAttribute("method") || "POST").toUpperCase();
      let action = this.getAttribute("action") || "";
      const fd = this.#collectFormData();
      const init = { method, redirect: "follow" };
      if (method === "GET") {
        const u = new URL(action, location.href);
        for (const [k, v] of fd.entries()) u.searchParams.append(k, v);
        action = u.toString();
      } else {
        init.body = fd;
      }
      const result = await fetchFragment(action, init);
      if (!result) return;
      const { status, nodes } = result;
      if ((status >= 200 && status < 300) || status === 422) {
        this.replaceWith(...nodes);
      }
    } finally {
      delete this.dataset.larivPostPending;
    }
  }
}

customElements.define("lariv-form", LarivForm);
