import { StreamLanguage } from "@codemirror/language";
import { registerCodeLanguage } from "./lariv-input-code-textarea.js";
import { lua } from "./lua/mode.js";

registerCodeLanguage("lua", () => StreamLanguage.define(lua));
