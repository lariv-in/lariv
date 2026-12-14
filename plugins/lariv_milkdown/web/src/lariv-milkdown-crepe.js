import { Crepe } from "@milkdown/crepe";
import { commandsCtx } from "@milkdown/kit/core";
import { defaultKeymap, history, historyKeymap } from "@codemirror/commands";
import { markdown } from "@codemirror/lang-markdown";
import { defaultHighlightStyle, syntaxHighlighting } from "@codemirror/language";
import { Compartment, EditorState } from "@codemirror/state";
import { EditorView, keymap, lineNumbers, placeholder as cmPlaceholder } from "@codemirror/view";
import { isTextAlignActive, setTextAlignCommand, textAlignPlugins } from "./text-align.js";

const ALIGN_ICONS = {
  left: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path d="M3 5h18v2H3V5zm0 4h12v2H3V9zm0 4h18v2H3v-2zm0 4h12v2H3v-2z"/></svg>`,
  center: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path d="M3 5h18v2H3V5zm3 4h12v2H6V9zm-3 4h18v2H3v-2zm3 4h12v2H6v-2z"/></svg>`,
  right: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path d="M3 5h18v2H3V5zm6 4h12v2H9V9zm-6 4h18v2H3v-2zm6 4h12v2H9v-2z"/></svg>`,
  justify: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path d="M3 5h18v2H3V5zm0 4h18v2H3V9zm0 4h18v2H3v-2zm0 4h18v2H3v-2z"/></svg>`,
};

const ALIGN_ITEMS = [
  { key: "align-left", align: "left", label: "Align left", icon: ALIGN_ICONS.left },
  { key: "align-center", align: "center", label: "Align center", icon: ALIGN_ICONS.center },
  { key: "align-right", align: "right", label: "Align right", icon: ALIGN_ICONS.right },
  { key: "align-justify", align: "justify", label: "Align justify", icon: ALIGN_ICONS.justify },
];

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

// The Go side replaces this literal with the served Milkdown Crepe CSS URLs.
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
:host([no-tabs]) [part="mode-toggle"] { display: none; }
:host([no-tabs]) [part="header"]:has(label[part="label"]:empty) { display: none; }
:host-context([data-theme="dark"]) {
  color: var(--lariv-base-content, #a6adbb);
}
[part="header"] {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  margin-bottom: 0.25rem;
}
[part="header"]:has(label[part="label"]:empty) {
  justify-content: flex-end;
}
label[part="label"] {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 0.25rem;
  font-size: 0.875rem;
  font-weight: 700;
  padding: 0;
  color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent);
}
label[part="label"]:empty { display: none; }
:host-context([data-theme="dark"]) label[part="label"] {
  color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent);
}
[part="mode-toggle"] {
  display: inline-flex;
  align-items: center;
  border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 15%, transparent);
  border-radius: 0.25rem;
  overflow: hidden;
  background: var(--lariv-base-200, #f4f4f5);
}
:host-context([data-theme="dark"]) [part="mode-toggle"] {
  border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent);
  background: var(--lariv-base-200, #191e24);
}
[part="mode-toggle"] button {
  border: 0;
  background: transparent;
  color: color-mix(in srgb, var(--lariv-base-content, #18181b) 70%, transparent);
  font: inherit;
  font-size: 0.75rem;
  font-weight: 600;
  padding: 0.25rem 0.625rem;
  cursor: pointer;
}
:host-context([data-theme="dark"]) [part="mode-toggle"] button {
  color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 70%, transparent);
}
[part="mode-toggle"] button[aria-pressed="true"] {
  background: var(--lariv-base-100, #fff);
  color: var(--lariv-primary, #422ad5);
}
:host-context([data-theme="dark"]) [part="mode-toggle"] button[aria-pressed="true"] {
  background: var(--lariv-base-100, #1d232a);
  color: var(--lariv-primary, #661ae6);
}
[part="control"] {
  width: 100%;
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  min-height: 12rem;
  border-radius: 0.25rem;
  background: var(--lariv-base-100, #fff);
  color: var(--lariv-base-content, #18181b);
  box-shadow: 0 1px 0 color-mix(in srgb, var(--lariv-base-content, #18181b) 2%, transparent) inset,
              0 -1px 0 rgb(255 255 255 / 0.1) inset;
}
:host-context([data-theme="dark"]) [part="control"] {
  background: var(--lariv-base-100, #1d232a);
  color: var(--lariv-base-content, #a6adbb);
}
[part="editor"],
[part="source"] {
  flex: 1 1 auto;
  display: flex;
  flex-direction: column;
}
[part="editor"][hidden],
[part="source"][hidden],
::slotted([slot="tab"][hidden]) {
  display: none;
}
::slotted([slot="tab"]) {
  flex: 1 1 auto;
  display: flex;
  flex-direction: column;
}
[part="source"] .cm-editor {
  flex: 1 1 auto;
  min-height: 12rem;
  font-size: 0.875rem;
  background: transparent;
  color: inherit;
}
[part="source"] .cm-editor.cm-focused {
  outline: none;
}
[part="source"] .cm-gutters {
  background: transparent;
  border-right: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 10%, transparent);
  color: color-mix(in srgb, var(--lariv-base-content, #18181b) 45%, transparent);
}
:host-context([data-theme="dark"]) [part="source"] .cm-gutters {
  border-right-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 15%, transparent);
  color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 45%, transparent);
}
[part="source"] .cm-content {
  padding: 0.625rem 0.5rem;
  caret-color: currentColor;
}
[part="editor"] .milkdown {
  flex: 1 1 auto;
  display: flex;
  flex-direction: column;
  min-height: 12rem;
}
[part="editor"] .ProseMirror {
  flex: 1 1 auto;
  min-height: 12rem;
  outline: none;
  max-width: none;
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

export class LarivMilkdownCrepe extends HTMLElement {
  static formAssociated = true;
  static observedAttributes = ["disabled", "readonly", "required", "label", "placeholder", "value"];

  #internals;
  #crepe = null;
  #cmView = null;
  #cmReadonly = new Compartment();
  #mode = "wysiwyg";
  #sourceDirty = false;
  #generation = 0;
  #value = "";
  #initialized = false;
  #suppressInput = false;
  #labelEl = null;
  #editorEl = null;
  #sourceEl = null;
  #wysiwygBtn = null;
  #markdownBtn = null;
  #modeToggleEl = null;
  #tabSlotEl = null;
  #customTabs = [];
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
<div part="header">
  <label part="label" id="label"></label>
  <div part="mode-toggle" role="group" aria-label="Editor mode">
    <button type="button" data-mode="wysiwyg" aria-pressed="true">WYSIWYG</button>
    <button type="button" data-mode="source" aria-pressed="false">Markdown</button>
  </div>
</div>
<div part="control">
  <div part="editor"></div>
  <div part="source" hidden></div>
  <slot name="tab"></slot>
</div>
<pre class="error" part="error" hidden></pre>`;
      this.#labelEl = this.shadowRoot.querySelector('[part="label"]');
      this.#editorEl = this.shadowRoot.querySelector('[part="editor"]');
      this.#sourceEl = this.shadowRoot.querySelector('[part="source"]');
      this.#modeToggleEl = this.shadowRoot.querySelector('[part="mode-toggle"]');
      this.#wysiwygBtn = this.shadowRoot.querySelector('[data-mode="wysiwyg"]');
      this.#markdownBtn = this.shadowRoot.querySelector('[data-mode="source"]');
      this.#tabSlotEl = this.shadowRoot.querySelector('slot[name="tab"]');
      this.#errorEl = this.shadowRoot.querySelector('[part="error"]');
      this.#wysiwygBtn?.addEventListener("click", () => this.#setMode("wysiwyg"));
      this.#markdownBtn?.addEventListener("click", () => this.#setMode("source"));
      this.#tabSlotEl?.addEventListener("slotchange", () => this.#syncTabs());
    }

    if (!this.#initialized) {
      if (this.hasAttribute("value")) {
        this.#value = this.getAttribute("value") ?? "";
      } else {
        this.#value = Array.from(this.childNodes)
          .filter((n) => n.nodeType === Node.TEXT_NODE)
          .map((n) => n.textContent ?? "")
          .join("");
      }
      this.#initialized = true;
    }

    this.#syncTabs();
    this.#syncLabel();
    this.#internals.setFormValue(this.#value);
    this.#mountEditor();
  }

  disconnectedCallback() {
    this.#generation++;
    if (this.#crepe) {
      this.#crepe.destroy();
      this.#crepe = null;
    }
    if (this.#cmView) {
      this.#cmView.destroy();
      this.#cmView = null;
    }
    if (this.#editorEl) {
      this.#editorEl.replaceChildren();
    }
    if (this.#sourceEl) {
      this.#sourceEl.replaceChildren();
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
    if (this.#mode === "source" && this.#cmView) {
      return this.#cmView.state.doc.toString();
    }
    if (this.#crepe) {
      try {
        return this.#crepe.getMarkdown();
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
    this.#suppressInput = true;
    try {
      if (this.#cmView) {
        const cur = this.#cmView.state.doc.toString();
        if (cur !== next) {
          this.#cmView.dispatch({
            changes: { from: 0, to: cur.length, insert: next },
          });
        }
        this.#sourceDirty = false;
      }
      if (this.#crepe) {
        this.#crepe.setMarkdown(next);
      }
    } finally {
      this.#suppressInput = false;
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

  get mode() {
    return this.#mode;
  }

  set mode(v) {
    this.#setMode(String(v ?? "wysiwyg"));
  }

  addTab({ key, label, element } = {}) {
    const panel = element || document.createElement("div");
    panel.setAttribute("slot", "tab");
    if (key) panel.setAttribute("data-tab", String(key));
    if (label) panel.setAttribute("data-label", String(label));
    this.appendChild(panel);
    return panel;
  }

  async #mountEditor() {
    const gen = ++this.#generation;
    const isReadonly = this.hasAttribute("disabled") || this.hasAttribute("readonly");
    const placeholderText = this.getAttribute("placeholder") || "";

    try {
      const featureConfigs = {
        [Crepe.Feature.Toolbar]: {
          buildToolbar: (builder) => {
            const group = builder.addGroup("alignment", "Alignment");
            for (const item of ALIGN_ITEMS) {
              group.addItem(item.key, {
                icon: item.icon,
                label: item.label,
                active: (ctx) => isTextAlignActive(ctx, item.align),
                onRun: (ctx) => {
                  ctx.get(commandsCtx).call(setTextAlignCommand.key, item.align);
                },
              });
            }
          },
        },
      };
      if (placeholderText) {
        featureConfigs[Crepe.Feature.Placeholder] = { text: placeholderText };
      }
      const crepe = new Crepe({
        root: this.#editorEl,
        defaultValue: this.#value,
        featureConfigs,
      });
      for (const plugin of textAlignPlugins) {
        crepe.editor.use(plugin);
      }
      crepe.on((listener) => {
        listener.markdownUpdated((_ctx, markdown, prevMarkdown) => {
          if (markdown === prevMarkdown) return;
          this.#value = markdown;
          this.#internals.setFormValue(markdown);
          this.#syncValidity();
          if (!this.#suppressInput) {
            this.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
            this.dispatchEvent(new Event("change", { bubbles: true, composed: true }));
          }
        });
      });

      await crepe.create();

      if (gen !== this.#generation || !this.isConnected) {
        await crepe.destroy();
        return;
      }
      if (isReadonly) {
        crepe.setReadonly(true);
      }
      this.#crepe = crepe;
      this.#syncValidity();
      this.#setError("");
    } catch (err) {
      if (gen !== this.#generation) return;
      this.#setError(err?.message || "Failed to initialize Milkdown Crepe editor");
    }
  }

  #syncTabs() {
    if (!this.#modeToggleEl || !this.#tabSlotEl) return;
    for (const btn of this.#modeToggleEl.querySelectorAll("button[data-custom-tab]")) {
      btn.remove();
    }
    const elements = this.#tabSlotEl.assignedElements({ flatten: true });
    this.#customTabs = elements.map((panel, idx) => {
      const key = panel.getAttribute("data-tab") || panel.getAttribute("id") || `tab-${idx}`;
      const label = panel.getAttribute("data-label") || panel.getAttribute("label") || panel.getAttribute("title") || key;
      const btn = document.createElement("button");
      btn.type = "button";
      btn.dataset.mode = key;
      btn.dataset.customTab = "true";
      btn.textContent = label;
      btn.setAttribute("aria-pressed", this.#mode === key ? "true" : "false");
      btn.addEventListener("click", () => this.#setMode(key));
      this.#modeToggleEl.appendChild(btn);
      panel.hidden = this.#mode !== key;
      return { key, label, panel, button: btn };
    });

    if (this.#mode !== "wysiwyg" && this.#mode !== "source" && !this.#customTabs.some((t) => t.key === this.#mode)) {
      this.#setMode("wysiwyg");
    }
  }

  #setMode(nextMode) {
    if (this.hasAttribute("no-tabs") && nextMode !== "wysiwyg") return;
    if (nextMode === this.#mode) return;
    const isBuiltin = nextMode === "wysiwyg" || nextMode === "source";
    const targetCustom = !isBuiltin ? this.#customTabs.find((t) => t.key === nextMode) : null;
    if (!isBuiltin && !targetCustom) return;

    const prevMode = this.#mode;
    if (prevMode === "wysiwyg" && this.#crepe) {
      try {
        this.#value = this.#crepe.getMarkdown();
      } catch {
        // Keep current #value if Crepe is not ready.
      }
    } else if (prevMode === "source" && this.#cmView) {
      this.#value = this.#cmView.state.doc.toString();
    }

    this.#mode = nextMode;
    if (this.#editorEl) this.#editorEl.hidden = nextMode !== "wysiwyg";
    if (this.#sourceEl) this.#sourceEl.hidden = nextMode !== "source";
    for (const tab of this.#customTabs) {
      tab.panel.hidden = tab.key !== nextMode;
      tab.button.setAttribute("aria-pressed", tab.key === nextMode ? "true" : "false");
    }
    this.#wysiwygBtn?.setAttribute("aria-pressed", nextMode === "wysiwyg" ? "true" : "false");
    this.#markdownBtn?.setAttribute("aria-pressed", nextMode === "source" ? "true" : "false");

    if (nextMode === "source") {
      this.#sourceDirty = false;
      this.#mountCodeMirror();
    } else if (nextMode === "wysiwyg" && this.#sourceDirty && this.#crepe) {
      this.#suppressInput = true;
      try {
        this.#crepe.setMarkdown(this.#value);
      } finally {
        this.#suppressInput = false;
        this.#sourceDirty = false;
      }
    }

    this.dispatchEvent(
      new CustomEvent("lariv-milkdown-tab-change", {
        bubbles: true,
        composed: true,
        detail: {
          mode: nextMode,
          prevMode,
          value: this.#value,
          panel: targetCustom ? targetCustom.panel : null,
        },
      }),
    );
  }

  #mountCodeMirror() {
    const isReadonly = this.hasAttribute("disabled") || this.hasAttribute("readonly");
    if (this.#cmView) {
      const cur = this.#cmView.state.doc.toString();
      this.#suppressInput = true;
      try {
        if (cur !== this.#value) {
          this.#cmView.dispatch({
            changes: { from: 0, to: cur.length, insert: this.#value },
          });
        }
      } finally {
        this.#suppressInput = false;
        this.#sourceDirty = false;
      }
      this.#syncReadonly();
      return;
    }

    const placeholderText = this.getAttribute("placeholder") || "";
    const extensions = [
      lineNumbers(),
      history(),
      keymap.of([...defaultKeymap, ...historyKeymap]),
      markdown(),
      syntaxHighlighting(defaultHighlightStyle, { fallback: true }),
      EditorView.lineWrapping,
      this.#cmReadonly.of([
        EditorState.readOnly.of(isReadonly),
        EditorView.editable.of(!isReadonly),
      ]),
      EditorView.updateListener.of((update) => {
        if (!update.docChanged) return;
        const next = update.state.doc.toString();
        this.#value = next;
        this.#internals.setFormValue(next);
        this.#syncValidity();
        if (!this.#suppressInput) {
          this.#sourceDirty = true;
          this.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
          this.dispatchEvent(new Event("change", { bubbles: true, composed: true }));
        }
      }),
    ];
    if (placeholderText) {
      extensions.push(cmPlaceholder(placeholderText));
    }
    this.#cmView = new EditorView({
      state: EditorState.create({
        doc: this.#value,
        extensions,
      }),
      parent: this.#sourceEl,
    });
  }

  #syncLabel() {
    if (!this.#labelEl) return;
    this.#labelEl.textContent = this.getAttribute("label") || "";
  }

  #syncReadonly() {
    const readonly = this.hasAttribute("disabled") || this.hasAttribute("readonly");
    if (this.#crepe) {
      try {
        this.#crepe.setReadonly(readonly);
      } catch {
        // Editor may not have mounted yet.
      }
    }
    if (this.#cmView) {
      this.#cmView.dispatch({
        effects: this.#cmReadonly.reconfigure([
          EditorState.readOnly.of(readonly),
          EditorView.editable.of(!readonly),
        ]),
      });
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

if (!customElements.get("lariv-milkdown-crepe")) {
  customElements.define("lariv-milkdown-crepe", LarivMilkdownCrepe);
}
