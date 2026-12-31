import { LarivMapBase, frameMap, num, syncZone, validPoint } from "./lariv-map-base.js";
import { priorityHex } from "./lariv-theme.js";

// Read-only map of one location.
//
//   <lariv-map-display latitude="12.97" longitude="77.59" range-meters="150"
//                      label="Office" user-latitude="12.971" user-longitude="77.594"
//                      user-label="Punch in"></lariv-map-display>
//
// Attributes: latitude, longitude, range-meters (draws the allowed circle), label (tooltip),
// user-latitude, user-longitude, user-label (a second, red marker), zoom (used when only one
// point is shown), style-url. Changing an attribute updates the map in place.
export class LarivMapDisplay extends LarivMapBase {
  static observedAttributes = [
    "latitude",
    "longitude",
    "range-meters",
    "label",
    "user-latitude",
    "user-longitude",
    "user-label",
    "zoom",
  ];

  #centerMarker = null;
  #userMarker = null;

  #point(latAttr, lngAttr) {
    const lat = num(this.getAttribute(latAttr));
    const lng = num(this.getAttribute(lngAttr));
    return validPoint(lat, lng) ? [lng, lat] : null;
  }

  #range() {
    const meters = num(this.getAttribute("range-meters"));
    return meters != null && meters > 0 ? meters : null;
  }

  initialView() {
    const center = this.#point("latitude", "longitude");
    return center ? { center, zoom: num(this.getAttribute("zoom")) ?? 15 } : super.initialView();
  }

  attributeChangedCallback(_name, previous, next) {
    if (previous === next) return;
    this.#sync(true);
  }

  mapCreated() {
    this.#sync(true);
  }

  styleReady() {
    this.#sync(false);
  }

  mapRemoving() {
    this.#centerMarker?.remove();
    this.#userMarker?.remove();
    this.#centerMarker = null;
    this.#userMarker = null;
  }

  #place(marker, at, options, label) {
    const map = this.map;
    const lib = this.maplibre;
    if (!at) {
      marker?.remove();
      return null;
    }
    const next = marker ?? new lib.Marker(options).setLngLat(at).addTo(map);
    next.setLngLat(at);
    const el = next.getElement();
    if (label) {
      el.title = label;
      el.setAttribute("aria-label", label);
    } else {
      el.removeAttribute("title");
      el.removeAttribute("aria-label");
    }
    return next;
  }

  #sync(refit) {
    const map = this.map;
    const lib = this.maplibre;
    if (!map || !lib) return;
    const center = this.#point("latitude", "longitude");
    const other = this.#point("user-latitude", "user-longitude");
    const meters = center ? this.#range() : null;

    this.#centerMarker = this.#place(this.#centerMarker, center, {}, this.getAttribute("label"));
    this.#userMarker = this.#place(this.#userMarker, other, { color: priorityHex(4, "danger") }, this.getAttribute("user-label"));

    if (this.styleLoaded) {
      syncZone(map, center?.[0] ?? null, center?.[1] ?? null, meters);
      this.mapStatus(center || other ? "" : "No location recorded.");
    }
    if (refit && (center || other)) {
      frameMap(lib, map, {
        center: center ?? other,
        meters,
        other: center ? other : null,
        zoom: num(this.getAttribute("zoom")) ?? 15,
      });
    }
  }
}

if (!customElements.get("lariv-map-display")) customElements.define("lariv-map-display", LarivMapDisplay);
