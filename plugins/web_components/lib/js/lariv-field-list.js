import { LarivFieldText } from "./lariv-field-text.js";

class LarivFieldList extends LarivFieldText {
  fieldStyle() {
    return `[part="body"] { padding-inline-start: 1rem; }
::slotted(*) { margin-inline-start: 1rem; }`;
  }
}

if (!customElements.get("lariv-field-list")) customElements.define("lariv-field-list", LarivFieldList);
