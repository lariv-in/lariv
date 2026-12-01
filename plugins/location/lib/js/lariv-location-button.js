import { LarivButtonSubmit } from "./lariv-button-submit.js";

const coarseOptions = { enableHighAccuracy: false, maximumAge: 300000, timeout: 10000 };
const fineOptions = { enableHighAccuracy: true, maximumAge: 0, timeout: 20000 };

function locate(options) {
  return new Promise((resolve) => {
    navigator.geolocation.getCurrentPosition(
      () => resolve("granted"),
      (error) => resolve(error?.code === 1 ? "denied" : "error"),
      options,
    );
  });
}

// Coarse and fine are separate geolocation requests. The browser shows one
// permission prompt; enableHighAccuracy selects approximate or precise location.
async function requestFineAndCoarse() {
  const [coarse, fine] = await Promise.all([locate(coarseOptions), locate(fineOptions)]);
  let permission = "prompt";
  if (coarse === "granted" || fine === "granted") permission = "granted";
  else if (coarse === "denied" || fine === "denied") permission = "denied";
  return { permission, coarse, fine };
}

class LarivLocationButton extends LarivButtonSubmit {
  static buttonType = "button";
  static defaultLabel = "";
  static defaultVariant = "plain";

  pending = false;
  settled = "";
  watching = false;

  connectedCallback() {
    if (!this.hasAttribute("shape")) this.setAttribute("shape", "square");
    if (!this.hasAttribute("size")) this.setAttribute("size", "sm");
    if (!this.hasAttribute("icon")) this.setAttribute("icon", "map-pin");
    if (!this.hasAttribute("aria-label")) this.setAttribute("aria-label", "Enable location");
    super.connectedCallback();
    this.sync();
    this.watchPermission();
  }

  watchPermission() {
    if (this.watching || !navigator.permissions?.query) return;
    this.watching = true;
    navigator.permissions
      .query({ name: "geolocation" })
      .then((perm) => {
        perm.addEventListener("change", () => {
          this.settled = perm.state;
          this.sync();
        });
      })
      .catch(() => {});
  }

  async permissionState() {
    if (!("geolocation" in navigator)) return "unsupported";
    if (this.settled === "granted" || this.settled === "denied") return this.settled;
    if (!navigator.permissions?.query) return "prompt";
    try {
      const perm = await navigator.permissions.query({ name: "geolocation" });
      return perm.state;
    } catch (_) {
      return "prompt";
    }
  }

  async sync() {
    const state = await this.permissionState();
    if (!this.isConnected) return;
    if (state === "prompt") {
      this.removeAttribute("hidden");
      this.style.removeProperty("display");
      return;
    }
    this.setAttribute("hidden", "");
    this.style.display = "none";
  }

  async onClick(event) {
    event.preventDefault();
    if (!("geolocation" in navigator) || this.pending) return;
    if ((await this.permissionState()) !== "prompt") return;
    this.pending = true;
    try {
      const detail = await requestFineAndCoarse();
      this.settled = detail.permission;
      document.dispatchEvent(new CustomEvent("lariv:location-permission", { detail }));
    } catch (_) {
      return;
    } finally {
      this.pending = false;
      this.sync();
    }
  }
}

if (!customElements.get("lariv-location-button")) {
  customElements.define("lariv-location-button", LarivLocationButton);
}
