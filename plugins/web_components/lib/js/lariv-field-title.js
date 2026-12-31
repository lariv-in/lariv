import { LarivFieldText } from "./lariv-field-text.js";

class LarivFieldTitle extends LarivFieldText {
  fieldStyle() {
    return `[part="body"] { font-size: 1.25rem; font-weight: 600; color: inherit; text-decoration: underline; }
`;
  }
}

if (!customElements.get("lariv-field-title")) customElements.define("lariv-field-title", LarivFieldTitle);
