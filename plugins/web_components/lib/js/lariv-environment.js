import { LarivInputSelect } from "./lariv-input-select.js";

export function readEnvironmentCookie() {
  if (typeof document === "undefined") return {};
  const match = document.cookie.match(/(?:^|;\s*)environment=([^;]*)/);
  if (!match) return {};
  try {
    const parsed = JSON.parse(decodeURIComponent(match[1]));
    return parsed && typeof parsed === "object" && !Array.isArray(parsed) ? parsed : {};
  } catch {
    return {};
  }
}

export function writeEnvironmentCookie(env) {
  if (typeof document === "undefined") return;
  const safe = env && typeof env === "object" && !Array.isArray(env) ? env : {};
  const encoded = encodeURIComponent(JSON.stringify(safe));
  document.cookie = `environment=${encoded}; path=/; SameSite=Lax; max-age=31536000`;
}

export function setEnvironmentValues(patch) {
  const env = readEnvironmentCookie();
  if (patch && typeof patch === "object") {
    for (const [k, v] of Object.entries(patch)) {
      if (v === undefined || v === null) delete env[k];
      else env[k] = v;
    }
  }
  writeEnvironmentCookie(env);
  return env;
}

export class LarivEnvironment extends LarivInputSelect {
  onChoose(choice) {
    const key = (this.getAttribute("env-key") || this.getAttribute("name") || "").trim();
    const val = choice ? choice.value : "";
    if (key) {
      const env = setEnvironmentValues({ [key]: val });
      this.dispatchEvent(new CustomEvent("lariv-environment-changed", {
        bubbles: true,
        composed: true,
        detail: { key, value: val, env },
      }));
    }
    if (this.hasAttribute("auto-reload")) {
      const form = this.closest("lariv-form");
      if (form?.shadowRoot?.querySelector("form")) {
        form.shadowRoot.querySelector("form").requestSubmit();
      } else {
        location.reload();
      }
    }
  }
}

if (!customElements.get("lariv-environment")) customElements.define("lariv-environment", LarivEnvironment);
