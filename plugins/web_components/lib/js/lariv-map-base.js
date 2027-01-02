import { priorityHex } from "./lariv-theme.js";

// Shared base for the map components.
//
// Lifecycle contract:
//   - The shadow DOM is built once, on first connect, and survives moves.
//   - Every connect mounts a fresh MapLibre map; every disconnect removes it.
//   - A mount that is still waiting for the library when the element disconnects is
//     abandoned, so no map is ever created for a detached element.
//   - Subclasses add per-map state in mapCreated/styleReady and release it in mapRemoving.
//     State that must survive a re-connect belongs on the element, not on the map.

export const DEFAULT_STYLE = "https://tiles.openfreemap.org/styles/liberty";
export const MIN_RANGE = 1;
export const MAX_RANGE = 100000;
export const DEFAULT_RANGE = 100;

const EARTH_RADIUS = 6378137;
const ZONE_SOURCE = "lariv-zone";

export function num(value) {
  if (value == null || value === "") return null;
  const n = Number(value);
  return Number.isFinite(n) ? n : null;
}

export function validPoint(lat, lng) {
  return lat != null && lng != null && Math.abs(lat) <= 90 && Math.abs(lng) <= 180;
}

export function clampRange(meters, min = MIN_RANGE, max = MAX_RANGE) {
  if (!Number.isFinite(meters)) return min;
  return Math.min(max, Math.max(min, meters));
}

// Point reached from (lng, lat) after travelling meters along bearingDeg.
export function destination(lng, lat, meters, bearingDeg) {
  const bearing = (bearingDeg * Math.PI) / 180;
  const lat1 = (lat * Math.PI) / 180;
  const lng1 = (lng * Math.PI) / 180;
  const angular = meters / EARTH_RADIUS;
  const lat2 = Math.asin(
    Math.sin(lat1) * Math.cos(angular) + Math.cos(lat1) * Math.sin(angular) * Math.cos(bearing),
  );
  const lng2 =
    lng1 +
    Math.atan2(
      Math.sin(bearing) * Math.sin(angular) * Math.cos(lat1),
      Math.cos(angular) - Math.sin(lat1) * Math.sin(lat2),
    );
  return [(((lng2 * 180) / Math.PI + 540) % 360) - 180, (lat2 * 180) / Math.PI];
}

export function distanceMeters(lng1, lat1, lng2, lat2) {
  const p1 = (lat1 * Math.PI) / 180;
  const p2 = (lat2 * Math.PI) / 180;
  const dLat = ((lat2 - lat1) * Math.PI) / 180;
  const dLng = ((lng2 - lng1) * Math.PI) / 180;
  const h =
    Math.sin(dLat / 2) * Math.sin(dLat / 2) +
    Math.cos(p1) * Math.cos(p2) * Math.sin(dLng / 2) * Math.sin(dLng / 2);
  return 2 * EARTH_RADIUS * Math.asin(Math.min(1, Math.sqrt(h)));
}

export function circleRing(lng, lat, meters, steps = 64) {
  const ring = [];
  for (let i = 0; i <= steps; i += 1) ring.push(destination(lng, lat, meters, (i / steps) * 360));
  return ring;
}

function zoneData(lng, lat, meters) {
  if (lng == null || lat == null || meters == null) return { type: "FeatureCollection", features: [] };
  return {
    type: "FeatureCollection",
    features: [
      {
        type: "Feature",
        properties: {},
        geometry: { type: "Polygon", coordinates: [circleRing(lng, lat, meters)] },
      },
    ],
  };
}

// Draw (or clear, when any argument is null) the range circle. Call only once the style loaded.
export function syncZone(map, lng, lat, meters) {
  const data = zoneData(lng, lat, meters);
  const source = map.getSource(ZONE_SOURCE);
  if (source) {
    source.setData(data);
    return;
  }
  map.addSource(ZONE_SOURCE, { type: "geojson", data });
  map.addLayer({
    id: `${ZONE_SOURCE}-fill`,
    type: "fill",
    source: ZONE_SOURCE,
    paint: { "fill-color": priorityHex(4, "selection"), "fill-opacity": 0.18 },
  });
  map.addLayer({
    id: `${ZONE_SOURCE}-line`,
    type: "line",
    source: ZONE_SOURCE,
    paint: { "line-color": priorityHex(8, "selection"), "line-width": 2 },
  });
}

// Fit the camera around a point, an optional range circle and an optional second point.
export function frameMap(lib, map, { center, meters, other, zoom = 15 }) {
  if (!center) return;
  const bounds = new lib.LngLatBounds();
  if (meters != null) {
    for (const pair of circleRing(center[0], center[1], meters)) bounds.extend(pair);
  } else {
    bounds.extend(center);
  }
  if (other) bounds.extend(other);
  if (meters == null && !other) {
    map.jumpTo({ center, zoom });
    return;
  }
  map.fitBounds(bounds, { padding: 36, maxZoom: 18, animate: false });
}

// The server writes the asset route into the page; nothing here hardcodes a path.
let routes;
function mapAssets() {
  if (!routes) {
    const block = document.querySelector("script[data-lariv-routes]");
    if (!block) throw new Error("lariv routes data block is missing");
    routes = JSON.parse(block.textContent);
  }
  if (!routes.maplibre) throw new Error("maplibre route is not configured");
  const version = encodeURIComponent(routes.maplibreVersion || "");
  const url = (name) => `${routes.maplibre.replace("{name}", name)}?v=${version}`;
  return { js: url("maplibre-gl.mjs"), css: url("maplibre-gl.css") };
}

let library = null;

// One import for the whole page. A failed load is not cached, so a later mount can retry.
export function loadMapLibre() {
  if (!library) {
    library = Promise.resolve()
      .then(() => import(mapAssets().js))
      .catch((error) => {
        library = null;
        throw error;
      });
  }
  return library;
}

const BASE_STYLE = `
:host { display: block; margin-block: 0.25rem; color: var(--lariv-color-0-text); font: inherit; font-family: Satoshi, sans-serif; }
:host([hidden]) { display: none; }
[part="frame"] { position: relative; }
[part="map"] { width: 100%; height: var(--lariv-map-height, 20rem); overflow: hidden; box-sizing: border-box; border: 1px solid var(--lariv-color-3); border-radius: 0.25rem; background: var(--lariv-color-1); }
[part="map-status"] { position: absolute; inset: 0; display: flex; align-items: center; justify-content: center; padding: 1rem; text-align: center; font-size: 0.875rem; pointer-events: none; color: inherit; font-style: italic; }
[part="map-status"]:empty { display: none; }
.maplibregl-ctrl-group:not(:empty) { box-shadow: none; border: 1px solid var(--lariv-color-3); }
.maplibregl-ctrl-attrib-button:focus, .maplibregl-ctrl-group button:focus, .maplibregl-ctrl-group button:focus:focus-visible { box-shadow: none; }
.maplibregl-popup-content, .maplibregl-user-location-dot:after { box-shadow: none; }
`;

export class LarivMapBase extends HTMLElement {
  #map = null;
  #lib = null;
  #token = 0;
  #observer = null;
  #styleLoaded = false;
  #built = false;

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  // ---- Hooks for subclasses ----------------------------------------------------------------

  headerHTML() { return ""; }
  footerHTML() { return ""; }
  componentStyle() { return ""; }
  // Once, after the shadow DOM exists.
  built(_root) {}
  // On every connect, before the map mounts, and on every disconnect, after it is removed.
  connected() {}
  disconnected() {}
  initialView() { return { center: [0, 20], zoom: 1.5 }; }
  // The map object exists but its style may still be loading. Markers and map events go here.
  mapCreated(_map, _lib) {}
  // The style finished loading. Sources and layers go here.
  styleReady(_map, _lib) {}
  // The map is about to be removed. Release markers and anything else tied to it.
  mapRemoving(_map) {}
  mapFailed(_error) {}

  // ---- State for subclasses ------------------------------------------------------------------

  get map() { return this.#map; }
  get maplibre() { return this.#lib; }
  get styleLoaded() { return this.#styleLoaded; }
  get canvas() { return this.shadowRoot.querySelector('[part="map"]'); }

  mapStatus(text) {
    const el = this.shadowRoot.querySelector('[part="map-status"]');
    if (el) el.textContent = text;
  }

  // ---- Custom element lifecycle -------------------------------------------------------------

  connectedCallback() {
    this.#build();
    this.connected();
    this.#mount();
  }

  disconnectedCallback() {
    this.#unmount();
    this.disconnected();
  }

  #build() {
    if (this.#built) return;
    this.#built = true;
    let css = "";
    try {
      css = `<link rel="stylesheet" href="${mapAssets().css}">`;
    } catch {
      // The stylesheet is optional for failure reporting; #mount reports the real error.
    }
    this.shadowRoot.innerHTML = `${css}<style>${BASE_STYLE}${this.componentStyle()}</style>
${this.headerHTML()}
<div part="frame"><div part="map" role="application"></div><div part="map-status" role="status"></div></div>
${this.footerHTML()}`;
    const label = this.getAttribute("aria-label") || this.getAttribute("label");
    if (label) this.canvas.setAttribute("aria-label", label);
    this.built(this.shadowRoot);
  }

  #mount() {
    if (this.#map) return;
    const token = ++this.#token;
    this.mapStatus("Loading map…");
    loadMapLibre().then(
      (lib) => {
        if (token !== this.#token || !this.isConnected) return;
        this.#create(lib);
      },
      (error) => {
        if (token !== this.#token) return;
        this.mapStatus("The map could not be loaded.");
        this.mapFailed(error);
      },
    );
  }

  #create(lib) {
    const view = this.initialView();
    let map;
    try {
      map = new lib.Map({
        container: this.canvas,
        style: this.getAttribute("style-url") || DEFAULT_STYLE,
        center: view.center,
        zoom: view.zoom,
        attributionControl: true,
      });
    } catch (error) {
      this.mapStatus("The map could not be started.");
      this.mapFailed(error);
      return;
    }
    this.#map = map;
    this.#lib = lib;
    this.#styleLoaded = false;
    map.addControl(new lib.NavigationControl({ showCompass: false }), "top-right");

    this.#observer = new ResizeObserver(() => {
      if (this.#map === map) map.resize();
    });
    this.#observer.observe(this.canvas);

    map.on("error", () => {
      if (this.#map === map && !this.#styleLoaded) this.mapStatus("Map tiles could not be loaded.");
    });
    map.once("load", () => {
      if (this.#map !== map) return;
      this.#styleLoaded = true;
      this.mapStatus("");
      map.resize();
      this.styleReady(map, lib);
    });
    this.mapCreated(map, lib);
  }

  #unmount() {
    // Invalidate a mount that is still waiting for the library.
    this.#token += 1;
    this.#observer?.disconnect();
    this.#observer = null;
    const map = this.#map;
    if (!map) return;
    this.#map = null;
    this.#styleLoaded = false;
    try {
      this.mapRemoving(map);
    } catch {
      // A subclass cleanup error must not keep the map alive.
    }
    try {
      map.remove();
    } catch {
      // Already removed.
    }
  }
}
