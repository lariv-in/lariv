import { fetchFragment } from "./lariv-runtime.js";
import { LarivButtonSubmit } from "./lariv-button-submit.js";

export class LarivButtonPost extends LarivButtonSubmit {
  static buttonType = "button";
  static defaultLabel = "";
  static method = "POST";

  onClick() {
    const action = this.getAttribute("action") || this.getAttribute("href");
    if (!action) return;
    fetchFragment(action, { method: this.constructor.method || "POST", body: new FormData() });
  }
}

if (!customElements.get("lariv-button-post")) customElements.define("lariv-button-post", LarivButtonPost);
