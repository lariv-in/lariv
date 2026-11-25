import { LarivFieldText } from "./lariv-field-text.js";

class LarivFieldPhone extends LarivFieldText {}

if (!customElements.get("lariv-field-phone")) customElements.define("lariv-field-phone", LarivFieldPhone);
