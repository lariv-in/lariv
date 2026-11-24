import { LarivButtonSubmit } from "./lariv-button-submit.js";

export class LarivButtonLink extends LarivButtonSubmit {
  static defaultLabel = "";
  static defaultVariant = "neutral";

  buttonHTML() {
    return `<a part="button">${this.iconHTML()}<span part="label"></span></a>`;
  }

  prepareButton(button) {
    const href = this.getAttribute("href");
    if (href) button.setAttribute("href", href);
  }

  onClick() {}
}

if (!customElements.get("lariv-button-link")) customElements.define("lariv-button-link", LarivButtonLink);
