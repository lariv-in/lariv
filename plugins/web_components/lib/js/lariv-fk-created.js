class LarivFkCreated extends HTMLElement {
  connectedCallback() {
    const forID = this.getAttribute("for") || "";
    const value = this.getAttribute("value") || "";
    let extras = {};
    const raw = this.getAttribute("extras");
    if (raw) {
      try {
        const parsed = JSON.parse(raw);
        if (parsed && typeof parsed === "object") extras = parsed;
      } catch {
        extras = {};
      }
    }
    const target = forID ? document.getElementById(forID) : null;
    if (target && value) {
      target.dispatchEvent(new CustomEvent("lariv-select", {
        bubbles: true,
        detail: {
          value,
          display: this.getAttribute("display") || "",
          name: target.getAttribute("name"),
          ...extras,
        },
      }));
    }
    this.closest("lariv-modal")?.remove();
    if (forID) {
      for (const modal of document.querySelectorAll("lariv-modal")) {
        if (modal.getAttribute("for") !== forID) continue;
        if (modal.querySelector("lariv-table, lariv-fs-picker")) modal.remove();
      }
    }
    this.remove();
  }
}

if (!customElements.get("lariv-fk-created")) customElements.define("lariv-fk-created", LarivFkCreated);
