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

class LarivSidebarMenu extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: flex; flex-direction: column; gap: 0.25rem; width: 100%; padding: 0 0 0.5rem 0; margin-bottom: 0.5rem; border-bottom: 1px solid var(--lariv-base-300, #eeeeee); box-sizing: border-box; font-family: Satoshi, sans-serif; }
:host-context([data-theme="dark"]) { border-bottom-color: var(--lariv-base-300, #15191e); }
:host([hidden]) { display: none; }
[part="title"] { font-size: 0.875rem; font-weight: 600; padding: 8px 12px; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 40%, transparent); }
:host-context([data-theme="dark"]) [part="title"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 40%, transparent); }
[part="title"]:empty { display: none; }
[part="body"] { display: flex; flex-direction: column; gap: 0.125rem; }
</style>
<div part="title"></div>
<div part="body"><slot></slot></div>`;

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

if (!customElements.get("lariv-sidebar-menu")) customElements.define("lariv-sidebar-menu", LarivSidebarMenu);
