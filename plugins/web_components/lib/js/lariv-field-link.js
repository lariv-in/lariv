import { LarivFieldText } from "./lariv-field-text.js";

export class LarivFieldLink extends LarivFieldText {
  static bodyTag = "a";

  fieldStyle() {
    return `[part="body"] { display: inline-block; color: var(--lariv-primary, #570df8); text-decoration: none; }
:host-context([data-theme="dark"]) [part="body"] { color: var(--lariv-primary, #661ae6); }
[part="body"]:hover { text-decoration: underline; }`;
  }

  decorateBody(body) {
    if (this.hasAttribute("href")) body.setAttribute("href", this.getAttribute("href"));
  }
}

if (!customElements.get("lariv-field-link")) customElements.define("lariv-field-link", LarivFieldLink);
