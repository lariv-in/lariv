import { LarivFieldTextArea } from "./lariv-field-text-area.js";

class LarivFieldMarkdown extends LarivFieldTextArea {}

if (!customElements.get("lariv-field-markdown")) customElements.define("lariv-field-markdown", LarivFieldMarkdown);
