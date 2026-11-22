class LarivInputCheckbox extends HTMLElement {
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
label[part="label"] { display: flex; align-items: center; gap: 0.5rem; font-weight: 700; }
</style>
<label part="label">
  <input part="control" type="checkbox" value="true">
  <span part="label-text"></span>
</label>`;

    const control = this.shadowRoot.querySelector('[part="control"]');
    this.shadowRoot.querySelector('[part="label-text"]').textContent = this.getAttribute("label") || "";
    if (this.hasAttribute("checked")) control.checked = true;
    if (this.hasAttribute("name")) control.name = this.getAttribute("name");
    if (this.hasAttribute("required")) control.required = true;

    const sync = () => {
      this.internals_.setFormValue(control.checked ? (control.value || "true") : null);
      if (this.hasAttribute("state")) {
        this.dispatchEvent(new CustomEvent("lariv-state-change", {
          bubbles: true,
          detail: { field: this.getAttribute("state"), value: control.checked },
        }));
      }
    };
    control.addEventListener("change", sync);
    sync();
  }

  get value() {
    const control = this.shadowRoot?.querySelector('[part="control"]');
    return control?.checked ? (control.value || "true") : "";
  }
}

customElements.define("lariv-input-checkbox", LarivInputCheckbox);
