import { LarivFieldText } from "./lariv-field-text.js";

class LarivFieldCheckbox extends LarivFieldText {
  fieldStyle() {
    return `:host { color: var(--lariv-error, #f87272); }
:host([checked]) { color: var(--lariv-success, #36d399); }`;
  }
}

if (!customElements.get("lariv-field-checkbox")) customElements.define("lariv-field-checkbox", LarivFieldCheckbox);
