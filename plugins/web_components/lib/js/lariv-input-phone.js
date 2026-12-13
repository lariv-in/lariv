import { LarivInputText } from "./lariv-input-text.js";
import { phone } from "./lariv-phone.js";

function readDefaultPhoneCountry() {
  const el = document.querySelector("script[data-lariv-config]");
  if (!el) return "";
  try {
    const parsed = JSON.parse(el.textContent || "{}");
    return typeof parsed.defaultCountry === "string" ? parsed.defaultCountry : "";
  } catch {
    return "";
  }
}

class LarivInputPhone extends LarivInputText {
  static controlType = "tel";

  controlHTML() {
    return `<input part="control" type="tel"><div part="error" hidden></div>`;
  }

  controlStyle() {
    return `
[part="control"][aria-invalid="true"] { border-color: var(--lariv-error, #f87272); }
[part="error"] { margin-top: 0.25rem; }
[part="error"][hidden] { display: none; }`;
  }

  #defaultCountry() {
    return (this.getAttribute("country") || readDefaultPhoneCountry()).trim().toUpperCase();
  }

  #validateRaw(raw) {
    const trimmed = raw.trim();
    if (trimmed === "") {
      if (this.hasAttribute("required")) {
        return { valid: false, formatted: "", error: "Phone number is required" };
      }
      return { valid: true, formatted: "", error: "" };
    }
    const opts = { validateMobilePrefix: false };
    if (!trimmed.startsWith("+")) {
      const country = this.#defaultCountry();
      if (country) opts.country = country;
    }
    const res = phone(trimmed, opts);
    if (res && res.isValid && res.phoneNumber) {
      return { valid: true, formatted: res.phoneNumber, error: "" };
    }
    return { valid: false, formatted: raw, error: "Invalid phone number" };
  }

  validate({ format = true } = {}) {
    const control = this.shadowRoot?.querySelector('[part="control"]');
    const errorEl = this.shadowRoot?.querySelector('[part="error"]');
    if (!control) return true;

    const { valid, formatted, error } = this.#validateRaw(control.value);
    if (errorEl) {
      errorEl.textContent = error;
      errorEl.hidden = valid;
    }
    control.setAttribute("aria-invalid", valid ? "false" : "true");
    this.internals_?.setValidity(valid ? {} : { customError: true }, error, control);

    if (valid && format && formatted !== control.value) {
      control.value = formatted;
      this.setAttribute("value", formatted);
      this.internals_?.setFormValue(formatted);
    }
    return valid;
  }

  focus() {
    this.shadowRoot?.querySelector('[part="control"]')?.focus();
  }

  connectedCallback() {
    const alreadyConnected = this.shadowRoot.childElementCount > 0;
    super.connectedCallback();
    if (alreadyConnected) return;

    const control = this.shadowRoot?.querySelector('[part="control"]');
    const errorEl = this.shadowRoot?.querySelector('[part="error"]');
    if (!control) return;

    control.addEventListener("input", () => {
      if (errorEl && !errorEl.hidden) {
        this.validate({ format: false });
      }
    });
    control.addEventListener("change", () => this.validate({ format: true }));
    control.addEventListener("blur", () => this.validate({ format: true }));

    if (control.value.trim() !== "") {
      this.validate({ format: true });
    }
  }
}

if (!customElements.get("lariv-input-phone")) customElements.define("lariv-input-phone", LarivInputPhone);
