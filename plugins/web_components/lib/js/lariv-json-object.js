{
  const href = "https://api.fontshare.com/v2/css?f[]=satoshi@400,500,700&display=swap";
  if (!document.querySelector("link[data-lariv-font='satoshi']")) {
    const link = document.createElement("link");
    link.rel = "stylesheet";
    link.href = href;
    link.dataset.larivFont = "satoshi";
    document.head.appendChild(link);
  }
}

/**
 * Form-associated input whose schema is defined by its child input elements.
 * Renders its child inputs and emits a JSON object `{ [name]: value }` as its value.
 *
 * - Supports optional initial hydration from a JSON object in the `value` attribute.
 * - Composes cleanly with nested <lariv-json-object> and <lariv-json-list> children.
 * - Supports `layout="row"` for horizontal flex layout of child fields.
 */
class LarivJsonObject extends HTMLElement {
  static formAssociated = true;

  constructor() {
    super();
    this.internals_ = this.attachInternals();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;

    const initialChildren = [...this.children];

    this.shadowRoot.innerHTML = `<style>
:host { display: block; margin-block: 0.25rem; color: var(--lariv-base-content, #1f2937); font: inherit; font-family: Satoshi, sans-serif; }
:host([hidden]) { display: none; }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }
label[part="label"] { display: flex; flex-direction: column; align-items: flex-start; gap: 0.25rem; font-size: 0.875rem; font-weight: 700; margin-bottom: 0.25rem; color: color-mix(in srgb, var(--lariv-base-content, #1f2937) 70%, transparent); }
label[part="label"]:empty { display: none; }
:host-context([data-theme="dark"]) label[part="label"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 70%, transparent); }
[part="fields"] { display: flex; flex-direction: column; gap: 0.5rem; }
:host([layout="row"]) [part="fields"] { flex-direction: row; flex-wrap: wrap; align-items: flex-end; }
:host([layout="row"]) [part="fields"] > * { flex: 1 1 12rem; min-width: 0; }
</style>
<label part="label"></label>
<div part="fields"></div>`;

    this.shadowRoot.querySelector('[part="label"]').textContent = this.getAttribute("label") || "";

    const fields = this.shadowRoot.querySelector('[part="fields"]');
    const initialRaw = this.getAttribute("value");
    let initialData = null;
    if (initialRaw) {
      try {
        const parsed = JSON.parse(initialRaw);
        if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
          initialData = parsed;
        }
      } catch {
        initialData = null;
      }
    }

    fields.append(...initialChildren);
    if (initialData) {
      this.#hydrate(fields, initialData, false);
    }

    const syncHandler = () => this.#sync();
    fields.addEventListener("input", syncHandler);
    fields.addEventListener("change", syncHandler);
    fields.addEventListener("lariv-selection-changed", syncHandler);
    fields.addEventListener("lariv-select", syncHandler);
    fields.addEventListener("lariv-state-change", syncHandler);

    this.#sync();
  }

  get object() {
    const fields = this.shadowRoot?.querySelector('[part="fields"]');
    if (!fields) return {};
    const out = {};
    const controls = [];
    const collect = (node) => {
      for (const el of node.children) {
        if (this.#isValueControl(el)) {
          controls.push(el);
          continue;
        }
        collect(el);
      }
    };
    collect(fields);

    for (const el of controls) {
      if (typeof el.formEntries === "function") {
        for (const [k, v] of el.formEntries()) out[k] = v;
        continue;
      }
      const name = el.getAttribute("name");
      if (!name) continue;
      const val = this.#readControlValue(el);
      if (Object.prototype.hasOwnProperty.call(out, name)) {
        if (Array.isArray(out[name])) out[name].push(val);
        else out[name] = [out[name], val];
      } else {
        out[name] = val;
      }
    }
    return out;
  }

  get value() {
    return JSON.stringify(this.object);
  }

  set value(v) {
    let data = v;
    if (typeof v === "string") {
      try {
        data = JSON.parse(v);
      } catch {
        data = null;
      }
    }
    const fields = this.shadowRoot?.querySelector('[part="fields"]');
    if (fields && data && typeof data === "object" && !Array.isArray(data)) {
      this.#hydrate(fields, data, true);
    }
    this.#sync();
  }

  #isValueControl(el) {
    return Boolean(el.constructor?.formAssociated)
      || el.localName === "input"
      || el.localName === "select"
      || el.localName === "textarea";
  }

  #readControlValue(el) {
    if (el.localName === "lariv-json-object") {
      return el.object;
    }
    if (el.localName === "lariv-json-list") {
      return el.items;
    }
    if (typeof el.formEntries === "function") {
      const obj = {};
      for (const [k, v] of el.formEntries()) obj[k] = v;
      return obj;
    }
    if (el.localName === "input" && el.type === "checkbox") {
      return el.checked;
    }
    const shadowControl = el.shadowRoot?.querySelector('[part="control"]');
    if (shadowControl?.type === "checkbox") {
      return shadowControl.checked;
    }
    if (typeof el.value !== "undefined") {
      return el.value;
    }
    return el.getAttribute("value") ?? "";
  }

  #hydrate(root, data, overwrite) {
    const walk = (node) => {
      for (const el of node.children) {
        if (this.#isValueControl(el)) {
          const name = el.getAttribute("name");
          if (name && Object.prototype.hasOwnProperty.call(data, name)) {
            const val = data[name];
            const shadowControl = el.shadowRoot?.querySelector('[part="control"]');
            if (el.localName === "input" && el.type === "checkbox") {
              if (overwrite || !el.hasAttribute("checked")) el.checked = Boolean(val);
            } else if (shadowControl?.type === "checkbox") {
              if (overwrite || !el.hasAttribute("checked")) {
                shadowControl.checked = Boolean(val);
                el.internals_?.setFormValue(shadowControl.checked ? (shadowControl.value || "true") : null);
              }
            } else if (el.localName === "lariv-json-object") {
              if (overwrite || !el.hasAttribute("value")) el.value = val;
            } else if (overwrite || !el.hasAttribute("value")) {
              const str = val == null ? "" : (typeof val === "object" ? JSON.stringify(val) : String(val));
              el.setAttribute("value", str);
              if ("value" in el) el.value = str;
            }
          }
          continue;
        }
        walk(el);
      }
    };
    walk(root);
  }

  #sync() {
    const json = this.value;
    this.internals_.setFormValue(json);
    this.setAttribute("value", json);
  }
}

if (!customElements.get("lariv-json-object")) {
  customElements.define("lariv-json-object", LarivJsonObject);
}
