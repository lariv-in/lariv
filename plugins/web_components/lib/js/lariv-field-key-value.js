import { LarivFieldText } from "./lariv-field-text.js";

class LarivFieldKeyValue extends LarivFieldText {
  fieldStyle() {
    return `[part="body"] { white-space: pre-wrap; margin-bottom: 1rem; padding-bottom: 1rem; border-bottom: 1px solid var(--lariv-color-2); }
`;
  }
}

if (!customElements.get("lariv-field-key-value")) customElements.define("lariv-field-key-value", LarivFieldKeyValue);
