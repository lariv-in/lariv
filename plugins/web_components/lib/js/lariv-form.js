import { fetchFragment } from "./lariv-runtime.js";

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


class LarivForm extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; color: var(--lariv-base-content, #1f2937); font: inherit; font-family: Satoshi, sans-serif; }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }
[part="form"] { display: flex; flex-direction: column; gap: 0.5rem; }
[part="fields"] { display: flex; flex-direction: column; gap: 0.5rem; }
:host([layout="inline"]) [part="fields"] { flex-direction: row; flex-wrap: wrap; align-items: flex-end; }
:host([layout="inline"]) slot[name="inputs"] { display: contents; }
:host([layout="inline"]) ::slotted([slot="inputs"]) { flex: 1 1 14rem; min-width: 0; }
:host([layout="inline"]) slot[name="actions"] { flex: 0 0 auto; }
:host([layout="inline"]) ::slotted([slot="actions"]) { width: auto; }
[part="title"] { font-size: 1.25rem; font-weight: 600; color: var(--lariv-primary, #422ad5); }
[part="title"]:empty, [part="subtitle"]:empty { display: none; }
[part="subtitle"] { font-size: 0.875rem; color: color-mix(in srgb, var(--lariv-base-content, #1f2937) 60%, transparent); }
:host-context([data-theme="dark"]) [part="subtitle"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent); }
[part="error"] { color: var(--lariv-error, #f87272); font-size: 0.875rem; }
</style>
<form part="form">
  <div part="heading">
    <div part="title"></div>
    <div part="subtitle"></div>
  </div>
  <div part="fields">
    <slot name="inputs"></slot>
    <slot name="actions"></slot>
  </div>
  <div part="error" hidden></div>
  <slot name="body"></slot>
</form>`;

    const form = this.shadowRoot.querySelector('[part="form"]');
    this.shadowRoot.querySelector('[part="title"]').textContent = this.getAttribute("title") || "";
    this.shadowRoot.querySelector('[part="subtitle"]').textContent = this.getAttribute("subtitle") || "";
    if (this.hasAttribute("action")) form.setAttribute("action", this.getAttribute("action"));
    form.addEventListener("submit", (e) => this.#onSubmit(e));
    this.addEventListener("lariv-filter-submit", () => {
      this.shadowRoot.querySelector('[part="form"]')?.requestSubmit();
    });
    if (this.hasAttribute("submit-on-selection")) {
      this.addEventListener("lariv-selection-changed", () => {
        this.shadowRoot.querySelector('[part="form"]')?.requestSubmit();
      });
    }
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

if (!customElements.get("lariv-form")) customElements.define("lariv-form", LarivForm);
