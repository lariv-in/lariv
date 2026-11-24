import { LarivInputText } from "./lariv-input-text.js";

class LarivInputDuration extends LarivInputText {}

if (!customElements.get("lariv-input-duration")) customElements.define("lariv-input-duration", LarivInputDuration);
