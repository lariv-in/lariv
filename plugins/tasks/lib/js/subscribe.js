(() => {
  const VAPID_URL = __VAPID_URL__;
  const SUBSCRIBE_URL = __SUBSCRIBE_URL__;

  function urlBase64ToUint8Array(base64String) {
    const padding = "=".repeat((4 - (base64String.length % 4)) % 4);
    const base64 = (base64String + padding).replace(/-/g, "+").replace(/_/g, "/");
    const raw = atob(base64);
    const output = new Uint8Array(raw.length);
    for (let i = 0; i < raw.length; i += 1) output[i] = raw.charCodeAt(i);
    return output;
  }

  async function existingSubscription() {
    if (!navigator.serviceWorker) return null;
    const reg = await navigator.serviceWorker.ready;
    return reg.pushManager.getSubscription();
  }

  async function vapidKey() {
    try {
      const res = await fetch(VAPID_URL, { credentials: "same-origin" });
      if (!res.ok) return "";
      return (await res.text()).trim();
    } catch (_) {
      return "";
    }
  }

  async function subscribe(key) {
    const reg = await navigator.serviceWorker.ready;
    const sub = await reg.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: urlBase64ToUint8Array(key),
    });
    await fetch(SUBSCRIBE_URL, {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(sub.toJSON()),
    });
  }

  async function ensureSubscription() {
    if (!("Notification" in window) || Notification.permission !== "granted" || !navigator.serviceWorker) return;
    const key = await vapidKey();
    if (!key) return;
    const current = await existingSubscription().catch(() => null);
    if (!current) await subscribe(key);
  }

  document.addEventListener("lariv:notifications-permission", () => {
    ensureSubscription().catch(() => {});
  });

  function boot() {
    ensureSubscription().catch(() => {});
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot);
  } else {
    boot();
  }
})();
