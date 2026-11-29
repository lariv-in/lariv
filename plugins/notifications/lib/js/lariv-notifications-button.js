import { LarivButtonSubmit } from "./lariv-button-submit.js";

class LarivNotificationsButton extends LarivButtonSubmit {
  static buttonType = "button";
  static defaultLabel = "";
  static defaultVariant = "plain";

  connectedCallback() {
    if (!this.hasAttribute("shape")) this.setAttribute("shape", "square");
    if (!this.hasAttribute("size")) this.setAttribute("size", "sm");
    if (!this.hasAttribute("icon")) this.setAttribute("icon", "bell");
    if (!this.hasAttribute("aria-label")) this.setAttribute("aria-label", "Enable notifications");
    super.connectedCallback();
    this.sync();
  }

  sync() {
    const available = "Notification" in window && Notification.permission === "default";
    if (available) {
      this.removeAttribute("hidden");
      this.style.removeProperty("display");
      return;
    }
    this.setAttribute("hidden", "");
    this.style.display = "none";
  }

  async onClick(event) {
    event.preventDefault();
    if (!("Notification" in window) || Notification.permission !== "default") return;
    let permission = Notification.permission;
    try {
      permission = await Notification.requestPermission();
    } catch (_) {
      return;
    }
    document.dispatchEvent(new CustomEvent("lariv:notifications-permission", { detail: { permission } }));
    this.sync();
  }
}

if (!customElements.get("lariv-notifications-button")) {
  customElements.define("lariv-notifications-button", LarivNotificationsButton);
}
