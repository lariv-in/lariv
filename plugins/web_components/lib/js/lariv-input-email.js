import { LarivInputText } from "./lariv-input-text.js";

class LarivInputEmail extends LarivInputText {
  static controlType = "email";
  static slottedControl = true;
}

if (!customElements.get("lariv-input-email")) customElements.define("lariv-input-email", LarivInputEmail);
