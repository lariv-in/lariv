import { LarivInputText } from "./lariv-input-text.js";

class LarivInputTime extends LarivInputText {
  static controlType = "time";
}

if (!customElements.get("lariv-input-time")) customElements.define("lariv-input-time", LarivInputTime);
