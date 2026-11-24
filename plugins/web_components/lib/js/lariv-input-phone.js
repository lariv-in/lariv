import { LarivInputText } from "./lariv-input-text.js";

class LarivInputPhone extends LarivInputText {
  static controlType = "tel";
}

if (!customElements.get("lariv-input-phone")) customElements.define("lariv-input-phone", LarivInputPhone);
