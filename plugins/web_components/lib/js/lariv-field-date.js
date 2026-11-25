import { LarivFieldText } from "./lariv-field-text.js";

class LarivFieldDate extends LarivFieldText {}

if (!customElements.get("lariv-field-date")) customElements.define("lariv-field-date", LarivFieldDate);
