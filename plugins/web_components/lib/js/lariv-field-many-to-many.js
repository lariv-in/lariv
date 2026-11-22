class LarivFieldManyToMany extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; }
:host([hidden]) { display: none; }
label[part="label"] { display: block; font-weight: 700; margin-bottom: 0.25rem; }
[part="control"] { width: 100%; box-sizing: border-box; }
[part="error"] { color: #b91c1c; font-size: 0.875rem; }
:host-context([data-theme="dark"]) [part="error"] { color: #fca5a5; }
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

customElements.define("lariv-field-many-to-many", LarivFieldManyToMany);
