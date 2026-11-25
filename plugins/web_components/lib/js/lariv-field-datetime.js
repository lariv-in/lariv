import { LarivFieldText } from "./lariv-field-text.js";

class LarivFieldDatetime extends LarivFieldText {}

if (!customElements.get("lariv-field-datetime")) customElements.define("lariv-field-datetime", LarivFieldDatetime);
