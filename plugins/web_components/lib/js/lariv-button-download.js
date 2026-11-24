import { LarivButtonLink } from "./lariv-button-link.js";

class LarivButtonDownload extends LarivButtonLink {
  prepareButton(button) {
    super.prepareButton(button);
    button.setAttribute("download", this.getAttribute("download") ?? "");
  }
}

if (!customElements.get("lariv-button-download")) customElements.define("lariv-button-download", LarivButtonDownload);
