import "./lariv-icon.js";

class LarivPwaInstall extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
    this._onPromptChange = () => this.syncVisibility();
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount === 0) {
      this.shadowRoot.innerHTML = `<style>
:host { display: inline-block; font-family: Satoshi, sans-serif; }
:host([hidden]) { display: none; }
button { display: inline-flex; align-items: center; justify-content: center; width: 2rem; height: 2rem; padding: 0; border-radius: 0.25rem; border: 1px solid var(--lariv-base-300, #eeeeee); background: var(--lariv-base-100, #ffffff); color: var(--lariv-base-content, #18181b); cursor: pointer; }
button:hover { background: color-mix(in srgb, var(--lariv-base-content, #18181b) 8%, transparent); }
button:focus-visible { outline: 2px solid var(--lariv-primary, #422ad5); outline-offset: 2px; }
:host-context([data-theme="dark"]) button { background: var(--lariv-base-100, #1d232a); color: var(--lariv-base-content, #a6adbb); border-color: var(--lariv-base-300, #15191e); }
:host-context([data-theme="dark"]) button:hover { background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 10%, transparent); }
:host-context([data-theme="dark"]) button:focus-visible { outline-color: var(--lariv-primary, #661ae6); }
</style>
<button type="button" part="button" aria-label="Install app"><lariv-icon name="download"></lariv-icon></button>`;
      this.shadowRoot.querySelector("button").addEventListener("click", (event) => this.install(event));
    }
    document.addEventListener("lariv:pwa-prompt-change", this._onPromptChange);
    window.addEventListener("beforeinstallprompt", this._onPromptChange);
    window.addEventListener("appinstalled", this._onPromptChange);
    this.syncVisibility();
  }

  disconnectedCallback() {
    document.removeEventListener("lariv:pwa-prompt-change", this._onPromptChange);
    window.removeEventListener("beforeinstallprompt", this._onPromptChange);
    window.removeEventListener("appinstalled", this._onPromptChange);
  }

  async syncVisibility() {
    const prompt = globalThis.__LARIV_PWA_INSTALL_PROMPT__;
    if (!prompt) {
      this.setAttribute("hidden", "");
      return;
    }
    if (typeof navigator.getInstalledRelatedApps === "function") {
      try {
        const apps = await navigator.getInstalledRelatedApps();
        if (Array.isArray(apps) && apps.length > 0) {
          this.setAttribute("hidden", "");
          return;
        }
      } catch (_) {}
    }
    this.removeAttribute("hidden");
  }

  async install(event) {
    event.preventDefault();
    const prompt = globalThis.__LARIV_PWA_INSTALL_PROMPT__;
    if (!prompt) return;
    prompt.prompt();
    try {
      await prompt.userChoice;
    } catch (_) {}
    globalThis.__LARIV_PWA_INSTALL_PROMPT__ = null;
    this.setAttribute("hidden", "");
    document.dispatchEvent(new Event("lariv:pwa-prompt-change"));
  }
}

if (!customElements.get("lariv-pwa-install")) {
  customElements.define("lariv-pwa-install", LarivPwaInstall);
}
