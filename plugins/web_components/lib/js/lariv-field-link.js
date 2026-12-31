import { LarivFieldText } from "./lariv-field-text.js";

export class LarivFieldLink extends LarivFieldText {
  static bodyTag = "a";

  fieldStyle() {
    return `[part="body"] { display: inline-block; color: inherit; text-decoration: underline; text-decoration: none; }
[part="body"]:hover { text-decoration: underline; }`;
  }

  decorateBody(body) {
    if (this.hasAttribute("href")) body.setAttribute("href", this.getAttribute("href"));
  }
}

if (!customElements.get("lariv-field-link")) customElements.define("lariv-field-link", LarivFieldLink);
