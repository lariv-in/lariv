import { LarivInputSelect } from "./lariv-input-select.js";

class LarivEnvironment extends LarivInputSelect {}

if (!customElements.get("lariv-environment")) customElements.define("lariv-environment", LarivEnvironment);
