import { LarivFieldText } from "./lariv-field-text.js";

class LarivFieldLink extends LarivFieldText {
  static labelTag = "a";

  fieldStyle() {
    return `[part="label"], [part="body"] { text-decoration: none; }
[part="body"] { color: var(--lariv-primary, #570df8); }
:host-context([data-theme="dark"]) [part="body"] { color: var(--lariv-primary, #661ae6); }
[part="label"]:hover, [part="body"]:hover { text-decoration: underline; }`;
  }

  decorateLabel(label) {
    if (this.hasAttribute("href")) label.setAttribute("href", this.getAttribute("href"));
  }
}

if (!customElements.get("lariv-field-link")) customElements.define("lariv-field-link", LarivFieldLink);
