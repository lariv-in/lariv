function renderAztecSvg(text, opts = {}) {
  if (!text) return "";
  return bwipjs.toSVG({
    bcid: "azteccode",
    text: String(text),
    scale: 3,
    eclevel: 23,
    includetext: false,
    ...(opts.binary ? { binarytext: true } : {}),
  });
}

class LarivAztec extends HTMLElement {
  static observedAttributes = ["value"];

  static toSvg(text, opts) {
    return renderAztecSvg(text, opts);
  }

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    this.#render();
  }

  attributeChangedCallback(name) {
    if (name === "value" && this.isConnected) this.#render();
  }

  #render() {
    const val = this.getAttribute("value") || "";
    const svg = renderAztecSvg(val);
    this.shadowRoot.innerHTML = svg
      ? `<style>:host{display:inline-block;}svg{display:block;width:100%;height:100%;}</style>${svg}`
      : "";
  }
}

if (!customElements.get("lariv-aztec")) {
  customElements.define("lariv-aztec", LarivAztec);
}
