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


class LarivFormListenBoostedPost extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; font-family: Satoshi, sans-serif; }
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
            if (el.constructor?.formAssociated && typeof el.formEntries === "function") {
              for (const [name, value] of el.formEntries()) body.append(name, value);
              continue;
            }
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

if (!customElements.get("lariv-form-listen-boosted-post")) customElements.define("lariv-form-listen-boosted-post", LarivFormListenBoostedPost);
