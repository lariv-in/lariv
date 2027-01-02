import { LarivFieldText } from "./lariv-field-text.js";

class LarivFieldTitle extends LarivFieldText {
  fieldStyle() {
    return `[part="label"], [part="body"] { font-size: 1.25rem; font-weight: 600; color: inherit; text-decoration: underline; }
[part="label"]:not(:empty) { display: block; }
`;
  }
}

if (!customElements.get("lariv-field-title")) customElements.define("lariv-field-title", LarivFieldTitle);
