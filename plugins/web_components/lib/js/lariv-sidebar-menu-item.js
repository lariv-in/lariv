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

class LarivSidebarMenuItem extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; font-family: Satoshi, sans-serif; }
:host([hidden]) { display: none; }
[part="link"] { display: flex; align-items: center; gap: 0.5rem; padding: 6px 12px; border-radius: 0.25rem; color: var(--lariv-base-content, #18181b); font-size: 0.875rem; text-decoration: none; cursor: pointer; }
:host-context([data-theme="dark"]) [part="link"] { color: var(--lariv-base-content, #a6adbb); }
[part="link"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #18181b) 10%, transparent); }
:host-context([data-theme="dark"]) [part="link"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 10%, transparent); }
[part="title"]:empty { display: none; }
:host([active]) [part="link"] { background: #242424; color: #e8e8e8; }
:host([active]):host-context([data-theme="dark"]) [part="link"] { background: #242424; color: #e8e8e8; }
</style>
<a part="link"><span part="title"></span><slot></slot></a>`;
    const link = this.shadowRoot.querySelector('[part="link"]');
    if (link && this.hasAttribute("href")) link.setAttribute("href", this.getAttribute("href"));

    const label = this.shadowRoot.querySelector('[part="label"]');
    if (label) label.textContent = this.getAttribute("label") || "";
    const control = this.shadowRoot.querySelector('[part="control"]');
    if (control) {
      for (const a of ["name", "value", "placeholder", "type", "min", "max", "step", "autocomplete", "inputmode"]) {
        if (this.hasAttribute(a)) control.setAttribute(a, this.getAttribute(a));
      }
      if (this.hasAttribute("required")) control.setAttribute("required", "");
      if (this.hasAttribute("disabled")) control.setAttribute("disabled", "");
      if (this.hasAttribute("checked") && control.type === "checkbox") control.checked = true;
      if (this.hasAttribute("multiple")) control.setAttribute("multiple", "");
      control.addEventListener("input", () => {
        if (this.internals_) {
          if (control.type === "checkbox") {
            this.internals_.setFormValue(control.checked ? (control.value || "true") : null);
          } else if (control.type === "file") {
            const fd = new FormData();
            for (const f of control.files) fd.append(this.getAttribute("name") || "file", f);
            this.internals_.setFormValue(fd);
          } else {
            this.internals_.setFormValue(control.value);
          }
        }
        if (this.hasAttribute("state") && control.type === "checkbox") {
          this.dispatchEvent(new CustomEvent("lariv-state-change", {
            bubbles: true,
            detail: { field: this.getAttribute("state"), value: control.checked }
          }));
        }
      });
      if (this.internals_) {
        if (control.type === "checkbox") {
          this.internals_.setFormValue(control.checked ? (control.value || "true") : null);
        } else if (control.type !== "file") {
          this.internals_.setFormValue(control.value);
        }
      }
    }
    const title = this.shadowRoot.querySelector('[part="title"]');
    if (title) title.textContent = this.getAttribute("title") || "";
  }
}

if (!customElements.get("lariv-sidebar-menu-item")) customElements.define("lariv-sidebar-menu-item", LarivSidebarMenuItem);
