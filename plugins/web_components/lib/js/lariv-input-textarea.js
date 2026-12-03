import { LarivInputText } from "./lariv-input-text.js";

class LarivInputTextarea extends LarivInputText {
  controlHTML() {
    return `<textarea part="control"></textarea>`;
  }

  connectedCallback() {
    const initialized = this.shadowRoot.childElementCount > 0;
    super.connectedCallback();
    if (!initialized && this.hasAttribute("value")) {
      const control = this.shadowRoot.querySelector('[part="control"]');
      if (control) {
        control.value = this.getAttribute("value");
        this.internals_?.setFormValue(control.value);
      }
    }
  }

  controlStyle() {
    return `[part="control"] { min-height: 6rem; height: auto; padding: 0.75rem; resize: vertical; }`;
  }
}

if (!customElements.get("lariv-input-textarea")) customElements.define("lariv-input-textarea", LarivInputTextarea);
