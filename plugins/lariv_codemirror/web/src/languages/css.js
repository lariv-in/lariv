import { css } from "@codemirror/lang-css";
import { registerCodeLanguage } from "./lariv-input-code-textarea.js";

registerCodeLanguage("css", () => css());
