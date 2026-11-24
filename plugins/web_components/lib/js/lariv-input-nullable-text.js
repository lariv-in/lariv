import { LarivInputText } from "./lariv-input-text.js";

class LarivInputNullableText extends LarivInputText {}

if (!customElements.get("lariv-input-nullable-text")) customElements.define("lariv-input-nullable-text", LarivInputNullableText);
