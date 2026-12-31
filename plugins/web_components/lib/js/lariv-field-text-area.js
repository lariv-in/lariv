import { LarivFieldText } from "./lariv-field-text.js";

export class LarivFieldTextArea extends LarivFieldText {
  fieldStyle() {
    return `[part="body"] { white-space: pre-wrap; border: 1px solid var(--lariv-color-2); padding: 0.5rem; border-radius: 0.375rem; }
`;
  }
}

if (!customElements.get("lariv-field-text-area")) customElements.define("lariv-field-text-area", LarivFieldTextArea);
