class LarivInputTernary extends HTMLElement {
  static formAssociated = true;

  constructor() {
    super();
    this.internals_ = this.attachInternals();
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
<label part="label"></label>
<select part="control">
  <option value="">—</option>
  <option value="true">Yes</option>
  <option value="false">No</option>
</select>`;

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

  get value() {
    const el = this.shadowRoot?.querySelector('[part="control"]');
    return el ? el.value : (this.getAttribute("value") || "");
  }
  set value(v) {
    this.setAttribute("value", v);
    const el = this.shadowRoot?.querySelector('[part="control"]');
    if (el) el.value = v;
    this.internals_?.setFormValue(v);
  }
  get files() {
    const el = this.shadowRoot?.querySelector('[part="control"]');
    return el?.files || null;
  }
}

customElements.define("lariv-input-ternary", LarivInputTernary);
