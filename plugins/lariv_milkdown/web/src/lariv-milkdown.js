import {
  Editor,
  defaultValueCtx,
  editorViewCtx,
  editorViewOptionsCtx,
  rootCtx,
} from "@milkdown/core";
import { clipboard } from "@milkdown/plugin-clipboard";
import { history } from "@milkdown/plugin-history";
import { indent } from "@milkdown/plugin-indent";
import { listener, listenerCtx } from "@milkdown/plugin-listener";
import { trailing } from "@milkdown/plugin-trailing";
import { commonmark } from "@milkdown/preset-commonmark";
import { gfm } from "@milkdown/preset-gfm";
import { nord } from "@milkdown/theme-nord";
import { getMarkdown, replaceAll } from "@milkdown/utils";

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

// The Go side replaces this literal with the served Milkdown CSS URLs.
const ASSETS = JSON.parse("__LARIV_MILKDOWN_ASSETS__");

const HOST_STYLE = `
:host {
  display: block;
  margin-block: 0.25rem;
  color: var(--lariv-base-content, #18181b);
  font: inherit;
  font-family: Satoshi, sans-serif;
}
:host([hidden]) { display: none; }
:host-context([data-theme="dark"]) {
  color: var(--lariv-base-content, #a6adbb);
}
label[part="label"] {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 0.25rem;
  font-size: 0.875rem;
  font-weight: 700;
  padding: 0;
  margin-bottom: 0.25rem;
  color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent);
}
label[part="label"]:empty { display: none; }
:host-context([data-theme="dark"]) label[part="label"] {
  color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent);
}
[part="control"] {
  width: 100%;
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  min-height: 8rem;
  border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent);
  border-radius: 0.25rem;
  background: var(--lariv-base-100, #fff);
  color: var(--lariv-base-content, #18181b);
  box-shadow: 0 1px 0 color-mix(in srgb, var(--lariv-base-content, #18181b) 2%, transparent) inset,
              0 -1px 0 rgb(255 255 255 / 0.1) inset;
}
:host-context([data-theme="dark"]) [part="control"] {
  border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent);
  background: var(--lariv-base-100, #1d232a);
  color: var(--lariv-base-content, #a6adbb);
}
[part="control"]:focus-within {
  outline: 2px solid var(--lariv-primary, #422ad5);
  outline-offset: 2px;
}
:host-context([data-theme="dark"]) [part="control"]:focus-within {
  outline-color: var(--lariv-primary, #661ae6);
}
[part="editor"] {
  flex: 1 1 auto;
  display: flex;
  flex-direction: column;
}
[part="editor"] .milkdown {
  flex: 1 1 auto;
  display: flex;
  flex-direction: column;
}
[part="editor"] .ProseMirror {
  flex: 1 1 auto;
  min-height: 8rem;
  padding: 0.625rem 0.75rem;
  outline: none;
  font-family: Satoshi, sans-serif;
  max-width: none;
  color: inherit;
}
:host([disabled]) [part="control"],
:host([readonly]) [part="control"] {
  opacity: 0.7;
  cursor: default;
}
.error {
  margin: 0.375rem 0 0;
  color: #b91c1c;
  font-size: 0.875rem;
  white-space: pre-wrap;
}
.error[hidden] { display: none; }
`;

export class LarivMilkdown extends HTMLElement {
  static formAssociated = true;
  static observedAttributes = ["disabled", "readonly", "required", "label", "placeholder", "value"];

  #internals;
  #editor = null;
  #generation = 0;
  #value = "";
  #initialized = false;
  #suppressInput = false;
  #labelEl = null;
  #editorEl = null;
  #errorEl = null;

  constructor() {
    super();
    this.#internals = this.attachInternals();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount === 0) {
      const links = (ASSETS.css || [])
        .map((href) => `<link rel="stylesheet" href="${href}">`)
        .join("\n");
      this.shadowRoot.innerHTML = `${links}
<style>${HOST_STYLE}</style>
<label part="label" id="label"></label>
<div part="control"><div part="editor"></div></div>
<pre class="error" part="error" hidden></pre>`;
      this.#labelEl = this.shadowRoot.querySelector('[part="label"]');
      this.#editorEl = this.shadowRoot.querySelector('[part="editor"]');
      this.#errorEl = this.shadowRoot.querySelector('[part="error"]');
    }

    if (!this.#initialized) {
      this.#value = this.hasAttribute("value")
        ? (this.getAttribute("value") ?? "")
        : (this.textContent ?? "");
      this.#initialized = true;
    }

    this.#syncLabel();
    this.#internals.setFormValue(this.#value);
    this.#mountEditor();
  }

  disconnectedCallback() {
    this.#generation++;
    if (this.#editor) {
      this.#editor.destroy();
      this.#editor = null;
    }
    if (this.#editorEl) {
      this.#editorEl.replaceChildren();
    }
  }

  attributeChangedCallback(name, oldVal, newVal) {
    if (oldVal === newVal) return;
    if (name === "label") {
      this.#syncLabel();
      return;
    }
    if (name === "disabled" || name === "readonly") {
      this.#syncReadonly();
      return;
    }
    if (name === "required") {
      this.#syncValidity();
      return;
    }
    if (name === "value" && this.#initialized && !this.#suppressInput) {
      this.value = newVal ?? "";
    }
  }

  get value() {
    if (this.#editor) {
      try {
        return this.#editor.action(getMarkdown());
      } catch {
        return this.#value;
      }
    }
    return this.#value;
  }

  set value(v) {
    const next = String(v ?? "");
    this.#value = next;
    this.#internals.setFormValue(next);
    this.#syncValidity();
    if (this.#editor) {
      this.#suppressInput = true;
      try {
        this.#editor.action(replaceAll(next));
      } finally {
        this.#suppressInput = false;
      }
    }
  }

  get disabled() {
    return this.hasAttribute("disabled");
  }

  set disabled(v) {
    if (v) this.setAttribute("disabled", "");
    else this.removeAttribute("disabled");
  }

  get readOnly() {
    return this.hasAttribute("readonly");
  }

  set readOnly(v) {
    if (v) this.setAttribute("readonly", "");
    else this.removeAttribute("readonly");
  }

  async #mountEditor() {
    const gen = ++this.#generation;
    const isReadonly = () => this.hasAttribute("disabled") || this.hasAttribute("readonly");
    const labelText = this.getAttribute("label") || "";
    const placeholderText = this.getAttribute("placeholder") || "";

    try {
      const editor = await Editor.make()
        .config((ctx) => {
          ctx.set(rootCtx, this.#editorEl);
          ctx.set(defaultValueCtx, this.#value);
          ctx.update(editorViewOptionsCtx, (prev) => {
            const prevAttrs = prev.attributes;
            return {
              ...prev,
              editable: () => !isReadonly(),
              attributes: (state) => {
                const base = typeof prevAttrs === "function" ? prevAttrs(state) : (prevAttrs || {});
                const attrs = { ...base };
                if (labelText) attrs["aria-labelledby"] = "label";
                else attrs["aria-label"] = placeholderText || "Markdown editor";
                if (this.hasAttribute("required")) attrs["aria-required"] = "true";
                return attrs;
              },
            };
          });
          ctx.get(listenerCtx).markdownUpdated((_ctx, markdown, prevMarkdown) => {
            if (markdown === prevMarkdown) return;
            this.#value = markdown;
            this.#internals.setFormValue(markdown);
            this.#syncValidity();
            if (!this.#suppressInput) {
              this.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
              this.dispatchEvent(new Event("change", { bubbles: true, composed: true }));
            }
          });
        })
        .config(nord)
        .use(commonmark)
        .use(gfm)
        .use(history)
        .use(clipboard)
        .use(indent)
        .use(trailing)
        .use(listener)
        .create();

      if (gen !== this.#generation || !this.isConnected) {
        editor.destroy();
        return;
      }
      this.#editor = editor;
      this.#syncValidity();
      this.#setError("");
    } catch (err) {
      if (gen !== this.#generation) return;
      this.#setError(err?.message || "Failed to initialize Milkdown editor");
    }
  }

  #syncLabel() {
    if (!this.#labelEl) return;
    this.#labelEl.textContent = this.getAttribute("label") || "";
  }

  #syncReadonly() {
    if (!this.#editor) return;
    const readonly = this.hasAttribute("disabled") || this.hasAttribute("readonly");
    try {
      this.#editor.action((ctx) => {
        const view = ctx.get(editorViewCtx);
        view.setProps({ editable: () => !readonly });
      });
    } catch {
      // Editor may not have mounted yet.
    }
  }

  #syncValidity() {
    if (!this.#editorEl) return;
    const empty = this.#value.trim() === "";
    if (this.hasAttribute("required") && empty) {
      this.#internals.setValidity(
        { valueMissing: true },
        "Please fill out this field.",
        this.#editorEl,
      );
    } else {
      this.#internals.setValidity({});
    }
  }

  #setError(text) {
    if (!this.#errorEl) return;
    this.#errorEl.textContent = text;
    this.#errorEl.hidden = text === "";
  }
}

if (!customElements.get("lariv-milkdown")) customElements.define("lariv-milkdown", LarivMilkdown);
