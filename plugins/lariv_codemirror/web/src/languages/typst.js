import { registerCodeLanguage } from "./lariv-input-code-textarea.js";
import { typst_lezer } from "codemirror-lang-typst/lezer";

registerCodeLanguage("typst", () => typst_lezer());
