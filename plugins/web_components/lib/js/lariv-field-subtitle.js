import { LarivFieldText } from "./lariv-field-text.js";

class LarivFieldSubtitle extends LarivFieldText {
  fieldStyle() {
    return `[part="body"] { font-size: 0.875rem; color: inherit; font-style: italic; }
`;
  }
}

if (!customElements.get("lariv-field-subtitle")) customElements.define("lariv-field-subtitle", LarivFieldSubtitle);
