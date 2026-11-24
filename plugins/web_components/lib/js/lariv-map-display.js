{
  const href = "https://api.fontshare.com/v2/css?f[]=satoshi@400,500,700&display=swap";
  if (!document.querySelector("link[data-lariv-font='satoshi']")) {
    const link = document.createElement("link");
    link.rel = "stylesheet";
    link.href = href;
    link.dataset.larivFont = "satoshi";
    document.head.appendChild(link);
  }
}

class LarivMapDisplay extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
    this.#map = null;
  }

  #map;

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; font-family: Satoshi, sans-serif; }
[part="map"] { width: 100%; height: 100%; min-height: 16rem; }
</style>
<div part="map"></div>`;

    const jsSrc = this.getAttribute("js-src");
    const cborSrc = this.getAttribute("cbor-src");
    const init = () => this.#initMap();
    if (jsSrc && !window.maplibregl) {
      const s = document.createElement("script");
      s.src = jsSrc;
      s.onload = () => {
        if (cborSrc) {
          const s2 = document.createElement("script");
          s2.src = cborSrc;
          s2.onload = init;
          document.head.appendChild(s2);
        } else {
          init();
        }
      };
      document.head.appendChild(s);
    } else {
      init();
    }
  }

  disconnectedCallback() {
    if (this.#map && typeof this.#map.remove === "function") {
      this.#map.remove();
      this.#map = null;
    }
  }

  #initMap() {
    const el = this.shadowRoot.querySelector('[part="map"]');
    const center = (this.getAttribute("center") || "0,0").split(",").map(Number);
    const zoom = Number(this.getAttribute("zoom") || "2");
    if (window.maplibregl) {
      this.#map = new window.maplibregl.Map({
        container: el,
        style: this.getAttribute("style-url") || "https://demotiles.maplibre.org/style.json",
        center: [center[0] || 0, center[1] || 0],
        zoom,
      });
      el.mapDisplayInstance = this.#map;
    }
  }
}

if (!customElements.get("lariv-map-display")) customElements.define("lariv-map-display", LarivMapDisplay);
