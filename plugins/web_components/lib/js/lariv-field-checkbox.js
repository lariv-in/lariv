import { LarivFieldText } from "./lariv-field-text.js";

class LarivFieldCheckbox extends LarivFieldText {
  fieldStyle() {
    return `:host { color: inherit; font-style: italic; }
:host([checked]) { color: inherit; font-weight: 700; }`;
  }
}

if (!customElements.get("lariv-field-checkbox")) customElements.define("lariv-field-checkbox", LarivFieldCheckbox);
