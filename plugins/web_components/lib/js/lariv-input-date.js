import { LarivInputText } from "./lariv-input-text.js";

class LarivInputDate extends LarivInputText {
  static controlType = "date";
}

if (!customElements.get("lariv-input-date")) customElements.define("lariv-input-date", LarivInputDate);
