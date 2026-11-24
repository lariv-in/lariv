import { LarivInputText } from "./lariv-input-text.js";

class LarivInputDatetime extends LarivInputText {
  static controlType = "datetime-local";
}

if (!customElements.get("lariv-input-datetime")) customElements.define("lariv-input-datetime", LarivInputDatetime);
