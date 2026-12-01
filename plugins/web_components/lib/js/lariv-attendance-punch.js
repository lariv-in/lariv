// Fills the punch form's latitude and longitude from the browser before submit.
class LarivAttendancePunch extends HTMLElement {
  #watchId = null;
  #pending = false;
  #listening = false;
  #onPermission = null;

  connectedCallback() {
    this.#arm();
    this.#listenForPermission();
  }

  disconnectedCallback() {
    this.#clearWatch();
    if (this.#onPermission) {
      document.removeEventListener("lariv:location-permission", this.#onPermission);
      this.#onPermission = null;
    }
  }

  // The location plugin's topbar button asks for coarse and fine permission, then
  // dispatches this event. A punch that is still waiting starts its watch again.
  #listenForPermission() {
    if (this.#onPermission) return;
    this.#onPermission = (event) => {
      if (!this.isConnected || event.detail?.permission !== "granted" || this.#ready()) return;
      this.#clearWatch();
      this.#arm();
    };
    document.addEventListener("lariv:location-permission", this.#onPermission);
  }

  async #arm() {
    await customElements.whenDefined("lariv-input-text");
    if (!this.isConnected) return;
    if (!this.#listening) {
      this.#listening = true;
      this.addEventListener("click", (event) => this.#onClick(event), true);
    }
    if (this.#watchId !== null) return;
    if (!navigator.geolocation) {
      this.#status("Location is unavailable in this browser.");
      return;
    }
    this.#status("Waiting for location…");
    this.#watchId = navigator.geolocation.watchPosition(
      (pos) => this.#apply(pos),
      () => this.#status("Allow location access to record where attendance was marked."),
      { enableHighAccuracy: true, maximumAge: 10000, timeout: 20000 },
    );
  }

  #clearWatch() {
    if (this.#watchId !== null && navigator.geolocation) {
      navigator.geolocation.clearWatch(this.#watchId);
    }
    this.#watchId = null;
  }

  #field(name) {
    return this.querySelector(`lariv-input-text[name="${name}"]`);
  }

  #apply(pos) {
    const lat = String(pos.coords.latitude);
    const lon = String(pos.coords.longitude);
    const latField = this.#field("latitude");
    const lonField = this.#field("longitude");
    if (latField) latField.value = lat;
    if (lonField) lonField.value = lon;
    this.#status("Location ready.");
  }

  #status(text) {
    const el = this.querySelector("[data-punch-location-status]");
    if (el) el.textContent = text;
  }

  #ready() {
    const lat = this.#field("latitude")?.value?.trim() ?? "";
    const lon = this.#field("longitude")?.value?.trim() ?? "";
    return lat !== "" && lon !== "";
  }

  #onClick(event) {
    const path = event.composedPath();
    const button = path.find((node) => node instanceof Element && node.localName === "lariv-button-submit");
    if (!button || !this.contains(button)) return;
    if (this.#ready()) return;
    event.preventDefault();
    event.stopPropagation();
    if (this.#pending) return;
    this.#pending = true;
    const submit = () => {
      this.#pending = false;
      button.closest("lariv-form")?.submitWith?.(button);
    };
    if (!navigator.geolocation) {
      submit();
      return;
    }
    this.#status("Waiting for location…");
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        this.#apply(pos);
        submit();
      },
      () => {
        this.#status("Allow location access to record where attendance was marked.");
        submit();
      },
      { enableHighAccuracy: true, maximumAge: 10000, timeout: 15000 },
    );
  }
}

if (!customElements.get("lariv-attendance-punch")) {
  customElements.define("lariv-attendance-punch", LarivAttendancePunch);
}
