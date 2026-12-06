function renderQrSvg(text) {
  if (!text) return "";
  const container = document.createElement("div");
  const qr = new QRCode(container, {
    text: String(text),
    width: 128,
    height: 128,
    correctLevel: QRCode.CorrectLevel.M,
  });
  const model = qr._oQRCode;
  if (!model) return "";
  const count = model.getModuleCount();
  let d = "";
  for (let r = 0; r < count; r++) {
    for (let c = 0; c < count; c++) {
      if (model.isDark(r, c)) {
        d += `M${c},${r}h1v1h-1z`;
      }
    }
  }
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${count} ${count}" shape-rendering="crispEdges"><rect width="${count}" height="${count}" fill="#ffffff"/><path fill="#000000" d="${d}"/></svg>`;
}

class LarivQRCode extends HTMLElement {
  static observedAttributes = ["value"];

  static toSvg(text) {
    return renderQrSvg(text);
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
    const svg = renderQrSvg(val);
    this.shadowRoot.innerHTML = svg
      ? `<style>:host{display:inline-block;}svg{display:block;width:100%;height:100%;}</style>${svg}`
      : "";
  }
}

if (!customElements.get("lariv-qrcode")) {
  customElements.define("lariv-qrcode", LarivQRCode);
}
