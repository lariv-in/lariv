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
:host { display: block; margin-block: 0.25rem; color: var(--lariv-base-content, #1f2937); font: inherit; font-family: Satoshi, sans-serif; }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }
label[part="label"] { display: flex; flex-direction: row; align-items: center; gap: 0.5rem; font-size: 0.875rem; font-weight: 700; cursor: pointer; color: color-mix(in srgb, var(--lariv-base-content, #1f2937) 70%, transparent); }
:host-context([data-theme="dark"]) label[part="label"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 70%, transparent); }
[part="control"] { appearance: none; width: 1.5rem; height: 1.5rem; margin: 0; flex: none; box-sizing: border-box; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #1f2937) 20%, transparent); border-radius: 0.25rem; background: var(--lariv-base-100, #fff); display: grid; place-content: center; }
:host-context([data-theme="dark"]) [part="control"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); background: var(--lariv-base-100, #1d232a); }
[part="control"]:checked { background: var(--lariv-primary, #570df8); border-color: var(--lariv-primary, #570df8); }
:host-context([data-theme="dark"]) [part="control"]:checked { background: var(--lariv-primary, #661ae6); border-color: var(--lariv-primary, #661ae6); }
[part="control"]:checked::after { content: ""; width: 0.3rem; height: 0.55rem; border: solid var(--lariv-primary-content, #fff); border-width: 0 2px 2px 0; transform: rotate(45deg); margin-bottom: 0.15rem; }
[part="control"]:focus { outline: 2px solid var(--lariv-primary, #570df8); outline-offset: 2px; }
:host-context([data-theme="dark"]) [part="control"]:focus { outline-color: var(--lariv-primary, #661ae6); }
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

if (!customElements.get("lariv-input-checkbox")) customElements.define("lariv-input-checkbox", LarivInputCheckbox);
