import { LarivButtonSubmit } from "./lariv-button-submit.js";

class LarivButtonClear extends LarivButtonSubmit {
  static buttonType = "button";
  static defaultLabel = "";
  static defaultVariant = "ghost";

  onClick() {
    const host = this.closest("lariv-form") || this.closest("form");
    if (!host) return;
    const visit = (root) => {
      root.querySelectorAll("input, select, textarea").forEach((el) => {
        if (el.getAttribute("name") === "page_size" || el.getAttribute("part") === "view") return;
        el.value = "";
        el.dispatchEvent(new Event("input", { bubbles: true }));
      });
      root.querySelectorAll("*").forEach((el) => {
        if (el.shadowRoot) visit(el.shadowRoot);
      });
    };
    visit(host);
    if (host.shadowRoot) visit(host.shadowRoot);
  }
}

if (!customElements.get("lariv-button-clear")) customElements.define("lariv-button-clear", LarivButtonClear);
