import { LarivInputSelect } from "./lariv-input-select.js";

class LarivInputTernary extends LarivInputSelect {
  connectedCallback() {
    if (this.shadowRoot.childElementCount === 0 && !this.querySelector("option")) {
      for (const [value, label] of [["", "—"], ["true", "Yes"], ["false", "No"]]) {
        const option = document.createElement("option");
        option.value = value;
        option.textContent = label;
        this.append(option);
      }
    }
    super.connectedCallback();
  }
}

if (!customElements.get("lariv-input-ternary")) customElements.define("lariv-input-ternary", LarivInputTernary);
