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

class LarivFieldManyToMany extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; font-family: Satoshi, sans-serif; }
:host([hidden]) { display: none; }
:host { display: flex; flex-direction: column; gap: 0.25rem; font-family: Satoshi, sans-serif; }
[part="label"] { display: block; font-size: 0.875rem; font-weight: 700; }
[part="label"]:empty { display: none; }
[part="body"] { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem; width: 100%; box-sizing: border-box; min-height: 3rem; padding: 0.5rem; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #1f2937) 20%, transparent); border-radius: 0.5rem; background: var(--lariv-base-100, #fff); }
:host-context([data-theme="dark"]) [part="body"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); background: var(--lariv-base-100, #1d232a); }
::slotted(*) { background: var(--lariv-base-200, #f2f2f2); border-radius: 0.5rem; padding: 0.25rem 0.5rem; }
:host-context([data-theme="dark"]) ::slotted(*) { background: var(--lariv-base-200, #191e24); color: var(--lariv-base-content, #a6adbb); }
</style>
<div part="label"></div>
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

if (!customElements.get("lariv-field-many-to-many")) customElements.define("lariv-field-many-to-many", LarivFieldManyToMany);
