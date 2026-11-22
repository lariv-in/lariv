import { fetchFragment } from "./lariv-runtime.js";

class LarivFormListenBoostedPost extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; }
</style>
<slot></slot>`;

    this.addEventListener("lariv-form-submit", async (e) => {
      const detail = e.detail || {};
      const expected = this.getAttribute("name");
      if (expected && detail.name !== expected) return;
      e.stopPropagation();
      if (this.dataset.larivPostPending) return;
      this.dataset.larivPostPending = "1";
      try {
        const action = this.getAttribute("action") || detail.action;
        if (!action) return;
        const form = detail.form;
        let body = detail.body;
        if (!body && form) {
          body = new FormData();
          // Prefer form-associated custom elements under the form host.
          const host = form.getRootNode()?.host || form;
          for (const el of (host.querySelectorAll?.("*") || [])) {
            if (el.constructor?.formAssociated && el.getAttribute("name")) {
              const name = el.getAttribute("name");
              if (el.files?.length) for (const f of el.files) body.append(name, f);
              else body.append(name, el.value ?? "");
            }
          }
        }
        await fetchFragment(action, { method: "POST", body: body || new FormData() });
      } finally {
        delete this.dataset.larivPostPending;
      }
    });
  }
}

customElements.define("lariv-form-listen-boosted-post", LarivFormListenBoostedPost);
