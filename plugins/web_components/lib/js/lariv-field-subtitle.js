import { LarivFieldText } from "./lariv-field-text.js";

class LarivFieldSubtitle extends LarivFieldText {
  fieldStyle() {
    return `[part="body"] { font-size: 0.875rem; color: #6b7280; }
:host-context([data-theme="dark"]) [part="body"] { color: var(--lariv-base-content, #a6adbb); }`;
  }
}

if (!customElements.get("lariv-field-subtitle")) customElements.define("lariv-field-subtitle", LarivFieldSubtitle);
