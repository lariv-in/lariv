import "./lariv-modal.js";
import { fetchFragment } from "./lariv-runtime.js";
import { LarivButton } from "./lariv-button.js";

export class LarivButtonModal extends LarivButton {
  static buttonType = "button";
  static defaultLabel = "";

  async onClick(e) {
    if (this.hasAttribute("disabled")) {
      e.preventDefault();
      return;
    }
    const href = this.getAttribute("href");
    if (!href) return;
    const result = await fetchFragment(href, { method: "GET" });
    if (!result) return;
    for (const node of result.nodes) document.body.appendChild(node);
  }
}

if (!customElements.get("lariv-button-modal")) customElements.define("lariv-button-modal", LarivButtonModal);
