import { markdown } from "@codemirror/lang-markdown";
import { registerCodeLanguage } from "./lariv-input-code-textarea.js";

registerCodeLanguage("markdown", () => markdown());
