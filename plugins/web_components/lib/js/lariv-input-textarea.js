import { LarivInputText } from "./lariv-input-text.js";

class LarivInputTextarea extends LarivInputText {
  controlHTML() {
    return `<textarea part="control"></textarea>`;
  }

  controlStyle() {
    return `[part="control"] { min-height: 6rem; height: auto; resize: vertical; }`;
  }
}

if (!customElements.get("lariv-input-textarea")) customElements.define("lariv-input-textarea", LarivInputTextarea);
