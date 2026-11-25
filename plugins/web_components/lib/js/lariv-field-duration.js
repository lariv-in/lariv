import { LarivFieldText } from "./lariv-field-text.js";

class LarivFieldDuration extends LarivFieldText {}

if (!customElements.get("lariv-field-duration")) customElements.define("lariv-field-duration", LarivFieldDuration);
