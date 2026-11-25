import { xml } from "@codemirror/lang-xml";
import { registerCodeLanguage } from "./lariv-input-code-textarea.js";

registerCodeLanguage("svg", () => xml());
