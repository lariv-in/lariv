import { LarivInputSelect } from "./lariv-input-select.js";

export class LarivInputSearchableSelect extends LarivInputSelect {
  controlStyle() {
    return this.listStyle();
  }

  matchingChoices() {
    const control = this.shadowRoot.querySelector('[part="control"]');
    const q = (control.value || "").trim().toLowerCase();
    return this.choices().filter((choice) => {
      if (!q) return true;
      return choice.label.toLowerCase().includes(q)
        || choice.value.toLowerCase().includes(q)
        || choice.description.toLowerCase().includes(q);
    });
  }

  connectedCallback() {
    super.connectedCallback();
    const control = this.shadowRoot?.querySelector('[part="control"]');
    if (!control) return;
    control.readOnly = false;
    control.setAttribute("aria-autocomplete", "list");
  }
}

if (!customElements.get("lariv-input-searchable-select")) customElements.define("lariv-input-searchable-select", LarivInputSearchableSelect);
