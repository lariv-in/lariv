import { LarivFieldText } from "./lariv-field-text.js";

class LarivFieldManyToMany extends LarivFieldText {
  fieldStyle() {
    return `:host { display: flex; flex-direction: column; gap: 0.25rem; }
[part="body"] { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem; width: 100%; box-sizing: border-box; min-height: 3rem; padding: 0.5rem; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #1f2937) 20%, transparent); border-radius: 0.5rem; background: var(--lariv-base-100, #fff); }
:host-context([data-theme="dark"]) [part="body"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); background: var(--lariv-base-100, #1d232a); }
::slotted(*) { background: var(--lariv-base-200, #f2f2f2); border-radius: 0.5rem; padding: 0.25rem 0.5rem; }
:host-context([data-theme="dark"]) ::slotted(*) { background: var(--lariv-base-200, #191e24); color: var(--lariv-base-content, #a6adbb); }`;
  }
}

if (!customElements.get("lariv-field-many-to-many")) customElements.define("lariv-field-many-to-many", LarivFieldManyToMany);
