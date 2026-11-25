import { LarivFieldText } from "./lariv-field-text.js";

class LarivFieldKeyValue extends LarivFieldText {
  fieldStyle() {
    return `[part="body"] { white-space: pre-wrap; margin-bottom: 1rem; padding-bottom: 1rem; border-bottom: 1px solid var(--lariv-base-300, #e5e6e6); }
:host-context([data-theme="dark"]) [part="body"] { border-bottom-color: var(--lariv-base-300, #15191e); color: var(--lariv-base-content, #a6adbb); }`;
  }
}

if (!customElements.get("lariv-field-key-value")) customElements.define("lariv-field-key-value", LarivFieldKeyValue);
