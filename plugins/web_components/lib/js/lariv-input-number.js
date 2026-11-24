import { LarivInputText } from "./lariv-input-text.js";

export class LarivInputNumber extends LarivInputText {
  static controlType = "number";
}

if (!customElements.get("lariv-input-number")) customElements.define("lariv-input-number", LarivInputNumber);
