import { LarivInputText } from "./lariv-input-text.js";

class LarivInputFile extends LarivInputText {
  static controlType = "file";

  controlStyle() {
    return `[part="control"] { height: auto; }`;
  }
}

if (!customElements.get("lariv-input-file")) customElements.define("lariv-input-file", LarivInputFile);
