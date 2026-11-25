import { LarivFieldText } from "./lariv-field-text.js";

class LarivFieldTime extends LarivFieldText {}

if (!customElements.get("lariv-field-time")) customElements.define("lariv-field-time", LarivFieldTime);
