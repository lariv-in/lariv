import { LarivInputText } from "./lariv-input-text.js";

class LarivInputDate extends LarivInputText {
  static controlType = "date";

  connectedCallback() {
    const first = this.shadowRoot.childElementCount === 0;
    super.connectedCallback();
    if (!first) return;
    const control = this.shadowRoot.querySelector('[part="control"]');
    control?.addEventListener("change", () => {
      this.dispatchEvent(new Event("change", { bubbles: true, composed: true }));
    });
  }
}

if (!customElements.get("lariv-input-date")) customElements.define("lariv-input-date", LarivInputDate);
