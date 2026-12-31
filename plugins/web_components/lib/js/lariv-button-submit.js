import { LarivButton } from "./lariv-button.js";

export class LarivButtonSubmit extends LarivButton {
  static buttonType = "submit";
  static defaultLabel = "Submit";
  static defaultVariant = "primary";

  onClick(e) {
    if (this.hasAttribute("disabled")) {
      e.preventDefault();
      return;
    }
    const formId = this.getAttribute("form");
    const form = formId ? document.getElementById(formId) : this.closest("lariv-form");
    if (form) {
      e.preventDefault();
      if (typeof form.submitWith === "function") {
        form.submitWith(this);
      } else {
        form.shadowRoot?.querySelector("form")?.requestSubmit();
      }
    }
  }
}

if (!customElements.get("lariv-button-submit")) {
  customElements.define("lariv-button-submit", LarivButtonSubmit);
}
