import { LarivInputText } from "./lariv-input-text.js";

class LarivInputPassword extends LarivInputText {
  static controlType = "password";
}

if (!customElements.get("lariv-input-password")) customElements.define("lariv-input-password", LarivInputPassword);
