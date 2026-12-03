import { LarivFieldText } from "./lariv-field-text.js";

class LarivFieldColor extends LarivFieldText {
  fieldStyle() {
    return `${super.fieldStyle()}
[part="body"] { display: inline-flex; align-items: center; gap: 0.5rem; }
[part="swatch"] { display: inline-block; width: 1rem; height: 1rem; border-radius: 0.25rem; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent); flex: none; }
:host-context([data-theme="dark"]) [part="swatch"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); }
[part="code"] { font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace; font-size: 0.875rem; font-weight: 600; }`;
  }

  decorateBody(body) {
    const raw = (this.getAttribute("value") || this.textContent || "").trim();
    if (!raw) return;
    body.textContent = "";
    const swatch = document.createElement("span");
    swatch.setAttribute("part", "swatch");
    swatch.style.backgroundColor = raw;
    const code = document.createElement("span");
    code.setAttribute("part", "code");
    code.textContent = raw;
    body.append(swatch, code);
  }
}

if (!customElements.get("lariv-field-color")) customElements.define("lariv-field-color", LarivFieldColor);
