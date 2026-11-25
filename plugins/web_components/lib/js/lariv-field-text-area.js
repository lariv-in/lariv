import { LarivFieldText } from "./lariv-field-text.js";

export class LarivFieldTextArea extends LarivFieldText {
  fieldStyle() {
    return `[part="body"] { white-space: pre-wrap; border: 1px solid var(--lariv-base-300, #e5e6e6); padding: 0.5rem; border-radius: 0.375rem; }
:host-context([data-theme="dark"]) [part="body"] { border-color: var(--lariv-base-300, #15191e); color: var(--lariv-base-content, #a6adbb); }`;
  }
}

if (!customElements.get("lariv-field-text-area")) customElements.define("lariv-field-text-area", LarivFieldTextArea);
