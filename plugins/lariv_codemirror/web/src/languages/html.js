import { html } from "@codemirror/lang-html";
import { registerCodeLanguage } from "./lariv-input-code-textarea.js";

registerCodeLanguage("html", () => html());
