import {
  DEFAULT_RANGE,
  LarivMapBase,
  MAX_RANGE,
  MIN_RANGE,
  clampRange,
  destination,
  distanceMeters,
  frameMap,
  num,
  syncZone,
  validPoint,
} from "./lariv-map-base.js";

// Map input for a point and a radius.
//
//   <lariv-input-location label="Attendance zone" latitude-name="attendance_latitude"
//       longitude-name="attendance_longitude" range-name="attendance_range_meters"
//       latitude="12.97" longitude="77.59" range-meters="150"></lariv-input-location>
//
// The user clicks the map, drags the pin, drags the blue handle on the circle edge, uses the
// browser location, or types the numbers. It submits three fields (see formEntries) and fires a
// bubbling "change" event whose detail is { latitude, longitude, rangeMeters }.
//
// Attributes: label, hint, latitude, longitude, range-meters (initial value), latitude-name,
// longitude-name, range-name, min-range, max-range, default-range, required, readonly, disabled,
// locate (ask for the browser location on first mount when empty), style-url.
export class LarivInputLocation extends LarivMapBase {
  static formAssociated = true;
  static observedAttributes = [
    "latitude",
    "longitude",
    "range-meters",
    "readonly",
    "disabled",
    "min-range",
    "max-range",
    "default-range",
    "label",
    "hint",
  ];

  #lat = null;
  #lng = null;
  #range = null;
  #formDisabled = false;
  #centerMarker = null;
  #handleMarker = null;
  #dragging = null;
  #geoToken = 0;
  #autoLocated = false;

  constructor() {
    super();
    this.internals_ = this.attachInternals();
  }

  // ---- Public API ----------------------------------------------------------------------------

  get location() {
    if (this.#lat == null || this.#lng == null) {
      return { latitude: null, longitude: null, rangeMeters: null };
    }
    return { latitude: this.#lat, longitude: this.#lng, rangeMeters: this.#range };
  }

  set location(next) {
    const lat = num(next?.latitude);
    const lng = num(next?.longitude);
    if (validPoint(lat, lng)) {
      this.#lat = lat;
      this.#lng = lng;
      const meters = num(next?.rangeMeters);
      this.#range = meters != null ? this.#clamp(meters) : (this.#range ?? this.#defaultRange());
    } else {
      this.#lat = null;
      this.#lng = null;
      this.#range = null;
    }
    this.#refresh();
    this.#frame();
  }

  // "latitude,longitude,range", or "" when no location is set.
  get value() {
    const { latitude, longitude, rangeMeters } = this.location;
    return latitude == null ? "" : `${latitude},${longitude},${rangeMeters}`;
  }

  set value(next) {
    const [lat, lng, range] = String(next ?? "").split(",");
    this.location = { latitude: lat, longitude: lng, rangeMeters: range };
  }

  clear() {
    this.#lat = null;
    this.#lng = null;
    this.#range = null;
    this.#setMessage("");
    this.#refresh();
    this.#emit();
  }

  // The entries lariv-form (and the form value below) submit. Empty strings mean "cleared".
  formEntries() {
    if (this.#isDisabled()) return [];
    const has = this.#lat != null;
    return [
      [this.getAttribute("latitude-name") || "latitude", has ? String(this.#lat) : ""],
      [this.getAttribute("longitude-name") || "longitude", has ? String(this.#lng) : ""],
      [this.getAttribute("range-name") || "range_meters", has && this.#range != null ? String(this.#range) : ""],
    ];
  }

  // ---- Form-associated callbacks -------------------------------------------------------------

  formResetCallback() {
    this.#readAttributes();
    this.#setMessage("");
    this.#refresh();
    this.#frame();
  }

  formDisabledCallback(disabled) {
    this.#formDisabled = disabled;
    this.#refresh();
  }

  formStateRestoreCallback(state) {
    try {
      this.location = JSON.parse(state);
    } catch {
      // Ignore a state this component did not write.
    }
  }

  attributeChangedCallback(name, previous, next) {
    if (previous === next) return;
    if (name === "latitude" || name === "longitude" || name === "range-meters") {
      this.#readAttributes();
      this.#refresh();
      this.#frame();
    } else if (name === "label" || name === "hint") {
      this.#renderLabels();
    } else {
      this.#refresh();
    }
  }

  // ---- Map lifecycle -------------------------------------------------------------------------

  headerHTML() {
    return `<label part="label"></label><div part="hint"></div>`;
  }

  footerHTML() {
    return `<div part="fields">
  <label>Latitude<input data-field="lat" type="number" step="any" min="-90" max="90" inputmode="decimal"></label>
  <label>Longitude<input data-field="lng" type="number" step="any" min="-180" max="180" inputmode="decimal"></label>
  <label>Range (meters)<input data-field="range" type="number" step="1" inputmode="numeric"></label>
</div>
<div part="actions">
  <button type="button" data-action="locate">Use my location</button>
  <button type="button" data-action="clear">Clear location</button>
</div>
<div part="message" role="status" aria-live="polite"></div>`;
  }

  componentStyle() {
    return `
:host-context([data-theme="dark"]) [part="label"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent); }
[part="label"] { display: block; margin-bottom: 0.25rem; font-size: 0.875rem; font-weight: 700; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); }
[part="label"]:empty, [part="hint"]:empty, [part="message"]:empty { display: none; }
[part="hint"] { margin-bottom: 0.25rem; font-size: 0.8125rem; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); }
[part="fields"] { display: flex; flex-wrap: wrap; gap: 0.75rem; margin-top: 0.5rem; }
[part="fields"] label { display: flex; flex-direction: column; gap: 0.25rem; flex: 1 1 9rem; font-size: 0.75rem; font-weight: 700; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); }
input { box-sizing: border-box; width: 100%; height: 2rem; padding: 0 0.5rem; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent); border-radius: 0.25rem; background: var(--lariv-base-100, #fff); color: inherit; font: inherit; font-size: 0.875rem; }
input:disabled { opacity: 0.6; }
input:focus-visible, button:focus-visible { outline: 2px solid var(--lariv-primary, #422ad5); outline-offset: 2px; }
[part="actions"] { display: flex; flex-wrap: wrap; gap: 0.5rem; margin-top: 0.5rem; }
button { height: 2rem; padding: 0 0.75rem; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent); border-radius: 0.25rem; background: var(--lariv-base-100, #fff); color: inherit; font: inherit; font-size: 0.875rem; font-weight: 600; cursor: pointer; }
button:disabled { opacity: 0.5; cursor: default; }
[part="message"] { margin-top: 0.5rem; font-size: 0.875rem; }
[part="message"][data-error] { color: var(--lariv-error, #f87272); }
`;
  }

  // Runs once. Listeners on the shadow DOM belong to this element, so they need no teardown.
  built(root) {
    const field = (name) => root.querySelector(`[data-field="${name}"]`);
    this.#renderLabels();

    for (const name of ["lat", "lng"]) field(name).addEventListener("change", () => this.#commitCoordinates());
    const range = field("range");
    range.addEventListener("input", () => {
      const meters = num(range.value);
      if (meters == null || this.#lat == null) return;
      this.#range = this.#clamp(meters);
      this.#live({ keepRangeInput: true });
    });
    range.addEventListener("change", () => {
      const meters = num(range.value);
      if (meters != null) this.#range = this.#clamp(meters);
      this.#refresh();
      if (this.#lat != null) this.#emit();
    });
    root.querySelector('[data-action="locate"]').addEventListener("click", () => this.#locate());
    root.querySelector('[data-action="clear"]').addEventListener("click", () => this.clear());
    this.#renderInputs();
    this.#syncForm();
  }

  connected() {
    if (this.hasAttribute("locate") && !this.#autoLocated && this.#lat == null && this.#editable()) {
      this.#autoLocated = true;
      this.#locate();
    }
  }

  disconnected() {
    // A pending geolocation callback is ignored once the element has left the page.
    this.#geoToken += 1;
  }

  initialView() {
    return this.#lat == null
      ? super.initialView()
      : { center: [this.#lng, this.#lat], zoom: 15 };
  }

  mapCreated(map) {
    map.on("click", (event) => {
      if (!this.#editable()) return;
      if (event.originalEvent?.target?.closest?.(".maplibregl-marker")) return;
      this.#setCenter(event.lngLat.lat, event.lngLat.lng);
    });
    this.#syncMap();
    this.#frame();
  }

  styleReady() {
    this.#syncMap();
    this.#frame();
  }

  mapRemoving() {
    this.#centerMarker?.remove();
    this.#handleMarker?.remove();
    this.#centerMarker = null;
    this.#handleMarker = null;
    this.#dragging = null;
  }

  mapFailed() {
    this.#setMessage("The map is unavailable. You can still type the coordinates.", true);
  }

  // ---- State ---------------------------------------------------------------------------------

  #min() { return num(this.getAttribute("min-range")) ?? MIN_RANGE; }
  #max() { return num(this.getAttribute("max-range")) ?? MAX_RANGE; }
  #clamp(meters) { return Math.round(clampRange(meters, this.#min(), this.#max())); }
  #defaultRange() { return this.#clamp(num(this.getAttribute("default-range")) ?? DEFAULT_RANGE); }
  #isDisabled() { return this.#formDisabled || this.hasAttribute("disabled"); }
  #editable() { return !this.#isDisabled() && !this.hasAttribute("readonly"); }

  #readAttributes() {
    const lat = num(this.getAttribute("latitude"));
    const lng = num(this.getAttribute("longitude"));
    const meters = num(this.getAttribute("range-meters"));
    if (validPoint(lat, lng)) {
      this.#lat = lat;
      this.#lng = lng;
      this.#range = meters != null ? this.#clamp(meters) : this.#defaultRange();
    } else {
      this.#lat = null;
      this.#lng = null;
      this.#range = meters != null ? this.#clamp(meters) : null;
    }
  }

  // A user action moved the point. The camera stays where the user put it unless frame is set.
  #setCenter(lat, lng, { frame = false } = {}) {
    this.#lat = lat;
    this.#lng = lng;
    if (this.#range == null) this.#range = this.#defaultRange();
    this.#setMessage("");
    this.#refresh();
    if (frame) this.#frame();
    this.#emit();
  }

  #commitCoordinates() {
    const root = this.shadowRoot;
    const latRaw = root.querySelector('[data-field="lat"]').value.trim();
    const lngRaw = root.querySelector('[data-field="lng"]').value.trim();
    if (latRaw === "" && lngRaw === "") {
      this.clear();
      return;
    }
    const lat = num(latRaw);
    const lng = num(lngRaw);
    if (!validPoint(lat, lng)) {
      this.#setMessage("Enter a latitude from -90 to 90 and a longitude from -180 to 180.", true);
      return;
    }
    this.#setCenter(lat, lng, { frame: true });
  }

  #locate() {
    if (!this.#editable()) return;
    if (!navigator.geolocation) {
      this.#setMessage("Location is unavailable in this browser.", true);
      return;
    }
    const token = ++this.#geoToken;
    this.#setMessage("Waiting for location…");
    navigator.geolocation.getCurrentPosition(
      (position) => {
        if (token !== this.#geoToken || !this.isConnected) return;
        this.#setCenter(position.coords.latitude, position.coords.longitude, { frame: true });
      },
      (error) => {
        if (token !== this.#geoToken || !this.isConnected) return;
        this.#setMessage(
          error?.code === 1 ? "Allow location access to use your location." : "Could not read your location.",
          true,
        );
      },
      { enableHighAccuracy: true, maximumAge: 0, timeout: 20000 },
    );
  }

  // ---- Rendering -----------------------------------------------------------------------------

  #setMessage(text, isError = false) {
    const el = this.shadowRoot.querySelector('[part="message"]');
    if (!el) return;
    el.textContent = text;
    if (isError) el.setAttribute("data-error", "");
    else el.removeAttribute("data-error");
  }

  // Full redraw: inputs, markers, circle, form value.
  #refresh() {
    this.#renderInputs();
    this.#syncMap();
    this.#syncForm();
  }

  // Cheap redraw while a marker or the range box is being dragged or typed in.
  #live({ keepRangeInput = false, keepHandle = false } = {}) {
    this.#renderInputs({ keepRangeInput });
    const map = this.map;
    if (map && this.styleLoaded) syncZone(map, this.#lng, this.#lat, this.#range);
    if (!keepHandle && this.#handleMarker && this.#lat != null && this.#range != null) {
      this.#handleMarker.setLngLat(destination(this.#lng, this.#lat, this.#range, 90));
    }
    this.#syncForm();
  }

  #renderLabels() {
    const root = this.shadowRoot;
    const label = root.querySelector('[part="label"]');
    const hint = root.querySelector('[part="hint"]');
    if (label) label.textContent = this.getAttribute("label") || "";
    if (hint) hint.textContent = this.getAttribute("hint") || "";
  }

  #renderInputs({ keepRangeInput = false } = {}) {
    const root = this.shadowRoot;
    const set = (name, value) => {
      const input = root.querySelector(`[data-field="${name}"]`);
      if (!input || root.activeElement === input) return;
      input.value = value == null ? "" : String(value);
    };
    set("lat", this.#lat);
    set("lng", this.#lng);
    if (!keepRangeInput) set("range", this.#range);
    const editable = this.#editable();
    for (const input of root.querySelectorAll("input")) input.disabled = !editable;
    const rangeInput = root.querySelector('[data-field="range"]');
    if (rangeInput) {
      rangeInput.min = String(this.#min());
      rangeInput.max = String(this.#max());
    }
    for (const button of root.querySelectorAll("button")) button.disabled = !editable;
  }

  #syncForm() {
    const data = new FormData();
    for (const [name, value] of this.formEntries()) data.append(name, value);
    this.internals_.setFormValue(data, JSON.stringify(this.location));
    const anchor = this.shadowRoot.querySelector('[data-field="lat"]');
    if (this.hasAttribute("required") && this.#lat == null && !this.#isDisabled()) {
      this.internals_.setValidity({ valueMissing: true }, "Choose a location on the map.", anchor ?? undefined);
    } else {
      this.internals_.setValidity({});
    }
  }

  #emit() {
    this.#syncForm();
    this.dispatchEvent(
      new CustomEvent("change", { bubbles: true, composed: true, detail: this.location }),
    );
  }

  #frame() {
    const map = this.map;
    if (!map || this.#lat == null) return;
    frameMap(this.maplibre, map, { center: [this.#lng, this.#lat], meters: this.#range });
  }

  #syncMap() {
    const map = this.map;
    const lib = this.maplibre;
    if (!map || !lib) return;
    const has = this.#lat != null && this.#lng != null;
    const editable = this.#editable();

    if (!has) {
      this.#centerMarker?.remove();
      this.#centerMarker = null;
    } else if (!this.#centerMarker) {
      const marker = new lib.Marker({ draggable: editable }).setLngLat([this.#lng, this.#lat]).addTo(map);
      marker.getElement().title = "Location";
      marker.on("dragstart", () => { this.#dragging = "center"; });
      marker.on("drag", () => {
        const at = marker.getLngLat().wrap();
        this.#lat = at.lat;
        this.#lng = at.lng;
        this.#live();
      });
      marker.on("dragend", () => {
        this.#dragging = null;
        this.#refresh();
        this.#emit();
      });
      this.#centerMarker = marker;
    } else {
      if (this.#dragging !== "center") this.#centerMarker.setLngLat([this.#lng, this.#lat]);
      this.#centerMarker.setDraggable(editable);
    }

    if (!has || this.#range == null || !editable) {
      this.#handleMarker?.remove();
      this.#handleMarker = null;
    } else {
      const edge = destination(this.#lng, this.#lat, this.#range, 90);
      if (!this.#handleMarker) {
        const el = document.createElement("div");
        el.title = "Drag to change the range";
        Object.assign(el.style, {
          width: "14px",
          height: "14px",
          borderRadius: "9999px",
          background: "#2563eb",
          border: "2px solid #fff",
          boxShadow: "0 0 0 1px #1e3a8a",
          cursor: "ew-resize",
        });
        const marker = new lib.Marker({ element: el, draggable: true }).setLngLat(edge).addTo(map);
        marker.on("dragstart", () => { this.#dragging = "handle"; });
        marker.on("drag", () => {
          if (this.#lat == null) return;
          const at = marker.getLngLat();
          this.#range = this.#clamp(distanceMeters(this.#lng, this.#lat, at.lng, at.lat));
          this.#live({ keepHandle: true });
        });
        marker.on("dragend", () => {
          this.#dragging = null;
          // Snap the handle back onto the circle edge.
          this.#refresh();
          this.#emit();
        });
        this.#handleMarker = marker;
      } else if (this.#dragging !== "handle") {
        this.#handleMarker.setLngLat(edge);
      }
    }

    if (this.styleLoaded) syncZone(map, this.#lng, this.#lat, has ? this.#range : null);
  }
}

if (!customElements.get("lariv-input-location")) customElements.define("lariv-input-location", LarivInputLocation);
