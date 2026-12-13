import { LarivFieldLink } from "./lariv-field-link.js";

class LarivFieldPhone extends LarivFieldLink {
  static bodyTag = "a";

  #syncHref(body) {
    if (!body) return;
    const explicit = (this.getAttribute("href") || "").trim();
    const raw = explicit || (this.textContent || "").trim().replace(/\s+/g, "");
    if (!raw) {
      body.removeAttribute("href");
      return;
    }
    body.setAttribute("href", raw.startsWith("tel:") ? raw : `tel:${raw}`);
  }

  decorateBody(body) {
    this.#syncHref(body);
    const slot = body.querySelector("slot");
    if (slot) {
      slot.addEventListener("slotchange", () => this.#syncHref(body));
    }
  }
}

if (!customElements.get("lariv-field-phone")) customElements.define("lariv-field-phone", LarivFieldPhone);
