import { LarivFieldText } from "./lariv-field-text.js";
import { priorityTextColor } from "./lariv-theme.js";

const checkmark = (color) =>
  `url("data:image/svg+xml,${encodeURIComponent(
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="${color}" stroke-width="2.25" stroke-linecap="round" stroke-linejoin="round"><path d="M3.5 8.5l3 3 6-6.5"/></svg>`
  )}")`;

class LarivFieldCheckbox extends LarivFieldText {
  static observedAttributes = ["checked"];

  fieldStyle() {
    return `:host { color: inherit; font-style: italic; }
:host([checked]) { color: inherit; font-weight: 700; }
[part="body"] { display: inline-flex; align-items: center; gap: 0.5rem; }
[part="indicator"] { display: inline-block; width: 1.25rem; height: 1.25rem; flex: none; box-sizing: border-box; border: 1.5px solid var(--lariv-color-4); border-radius: 0.25rem; background-color: var(--lariv-color-0); background-repeat: no-repeat; background-position: center; background-size: 0.85rem; }
:host([checked]) [part="indicator"] { background-color: var(--lariv-selection-6); border-color: var(--lariv-selection-6); background-image: var(--lariv-checkbox-check); }`;
  }

  decorateBody(body) {
    const indicator = document.createElement("span");
    indicator.setAttribute("part", "indicator");
    indicator.setAttribute("role", "checkbox");
    indicator.setAttribute("aria-disabled", "true");
    indicator.setAttribute("aria-checked", this.hasAttribute("checked") ? "true" : "false");
    body.prepend(indicator);
  }

  connectedCallback() {
    super.connectedCallback();
    const indicator = this.shadowRoot?.querySelector('[part="indicator"]');
    if (!indicator) return;
    if (!this._onThemeChanged) {
      this._onThemeChanged = () => {
        indicator.style.setProperty("--lariv-checkbox-check", checkmark(priorityTextColor(6, "selection")));
      };
    }
    this._onThemeChanged();
    document.addEventListener("lariv-theme-changed", this._onThemeChanged);
  }

  disconnectedCallback() {
    if (this._onThemeChanged) document.removeEventListener("lariv-theme-changed", this._onThemeChanged);
  }

  attributeChangedCallback(name) {
    if (name !== "checked") return;
    const indicator = this.shadowRoot?.querySelector('[part="indicator"]');
    if (indicator) indicator.setAttribute("aria-checked", this.hasAttribute("checked") ? "true" : "false");
  }
}

if (!customElements.get("lariv-field-checkbox")) customElements.define("lariv-field-checkbox", LarivFieldCheckbox);
