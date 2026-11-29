import { javascript } from "@codemirror/lang-javascript";
import { registerCodeLanguage } from "./lariv-input-code-textarea.js";

registerCodeLanguage("json", () => javascript());
