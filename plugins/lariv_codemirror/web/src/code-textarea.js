// <lariv-input-code-textarea>: a multi-line CodeMirror input that behaves like a
// textarea. Enter inserts a newline, text wraps, and the value submits with the form.
//
// Attributes: label, name, value, placeholder, language, required, disabled.
//
// Languages: `language="<name>"` selects a language module. The modules ship with the
// lariv_codemirror plugin (css, html, js, markdown, svg, typst, lucene) and load the first time an
// editor asks for them from /web-components/lariv-code-language-<name>.js. Other plugins
// add languages through the codemirror.languages bus key, which RegisterCodeLanguage serves.
//
// A language module imports from "./lariv-input-code-textarea.js" and calls
// registerCodeLanguage(name, factory) when it is evaluated. The bundler marks every
// @codemirror/* and @lezer/* import as shared with this module, so there is one copy of
// @codemirror/state. A second copy breaks extension matching.
import { autocompletion } from "@codemirror/autocomplete";
import {
  history,
  historyKeymap,
  insertNewlineAndIndent,
  standardKeymap,
} from "@codemirror/commands";
import { foldGutter, foldKeymap, syntaxHighlighting } from "@codemirror/language";
import { Compartment, EditorState } from "@codemirror/state";
import { drawSelection, EditorView, keymap, lineNumbers, placeholder } from "@codemirror/view";
import { classHighlighter } from "@lezer/highlight";
import { findCodeLanguage, isValidCodeLanguageName, registerCodeLanguage } from "./code/registry.js";

// The shared CodeMirror surface. Language modules and the singleline element import from
// this bundle, so they all use the same copy of each package.
export * from "@codemirror/autocomplete";
export * from "@codemirror/commands";
export * from "@codemirror/language";
export * from "@codemirror/lint";
export * from "@codemirror/state";
export * from "@codemirror/view";
export * from "@lezer/common";
export * from "@lezer/highlight";
export * from "@lezer/lr";
export { findCodeLanguage, isValidCodeLanguageName, registerCodeLanguage };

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

// The component route template comes from the data block Document writes into the page. It is read
// here, not hardcoded, and {name} is filled with the language's component tag plus .js.
let componentRoute;
function componentRouteTemplate() {
  if (!componentRoute) {
    componentRoute = JSON.parse(document.querySelector("script[data-lariv-routes]").textContent).component;
  }
  return componentRoute;
}

// Loads a language that is not in the bundle. The module registers itself on evaluation.
export async function loadCodeLanguage(name) {
  if (!isValidCodeLanguageName(name)) return null;
  try {
    await import(componentRouteTemplate().replace("{name}", `lariv-code-language-${name}.js`));
  } catch {
    return null;
  }
  return findCodeLanguage(name);
}

function readOnlyExtensions(disabled) {
  if (!disabled) return [];
  return [EditorState.readOnly.of(true), EditorView.editable.of(false)];
}

const hostStyle = `<style>
:host { display: block; margin-block: 0.25rem; color: var(--lariv-base-content, #18181b); font: inherit; font-family: Satoshi, sans-serif; }
:host([hidden]) { display: none; }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }
label[part="label"] { display: flex; flex-direction: column; align-items: flex-start; gap: 0.25rem; font-size: 0.875rem; font-weight: 700; padding: 0; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); }
:host-context([data-theme="dark"]) label[part="label"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent); }
[part="control"] { width: 100%; box-sizing: border-box; display: flex; flex-direction: column; height: 8rem; min-height: 6rem; overflow: hidden; resize: vertical; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent); border-radius: 0.25rem; background: var(--lariv-base-100, #fff); color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); font: inherit; font-size: 0.875rem; font-weight: 700; box-shadow: 0 1px 0 color-mix(in srgb, var(--lariv-base-content, #18181b) 2%, transparent) inset, 0 -1px 0 rgb(255 255 255 / 0.1) inset; }
:host-context([data-theme="dark"]) [part="control"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); background: var(--lariv-base-100, #1d232a); color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent); }
[part="control"]:focus-within { outline: 2px solid var(--lariv-primary, #422ad5); outline-offset: 2px; }
:host-context([data-theme="dark"]) [part="control"]:focus-within { outline-color: var(--lariv-primary, #661ae6); }
[part="control"] .cm-editor { flex: 1 1 auto; min-height: 0; height: 100%; background: transparent; color: inherit; }
[part="control"] .cm-editor.cm-focused { outline: none; }
[part="control"] .cm-scroller { overflow: auto; font-family: Satoshi, sans-serif; line-height: 1.5; }
[part="control"] .cm-content { padding: 0.5rem 0.75rem; caret-color: currentColor; font-family: inherit; font-size: 0.875rem; font-weight: 700; }
[part="control"] .cm-line { padding: 0; }
[part="control"] .cm-gutters { background: transparent; border: none; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 40%, transparent); font-size: 0.875rem; }
:host-context([data-theme="dark"]) [part="control"] .cm-gutters { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 40%, transparent); }
[part="control"] .cm-lineNumbers .cm-gutterElement { min-width: 2.5ch; padding: 0 0.5rem 0 0.75rem; font-variant-numeric: tabular-nums; }
[part="control"] .cm-foldGutter .cm-gutterElement { cursor: pointer; padding: 0 0.25rem; }
[part="control"] .cm-foldPlaceholder { background: transparent; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent); border-radius: 0.25rem; color: inherit; padding: 0 0.25rem; }
:host-context([data-theme="dark"]) [part="control"] .cm-foldPlaceholder { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); }
[part="control"] .cm-placeholder { color: color-mix(in srgb, var(--lariv-base-content, #18181b) 40%, transparent); font-weight: 700; }
:host-context([data-theme="dark"]) [part="control"] .cm-placeholder { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 40%, transparent); }
[part="control"] .cm-tooltip { z-index: 30; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent); border-radius: 0.25rem; background: var(--lariv-base-100, #fff); color: var(--lariv-base-content, #18181b); font-family: Satoshi, sans-serif; font-size: 0.875rem; }
:host-context([data-theme="dark"]) [part="control"] .cm-tooltip { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); background: var(--lariv-base-100, #1d232a); color: var(--lariv-base-content, #a6adbb); }
[part="control"] .cm-tooltip-autocomplete ul li[aria-selected] { background: var(--lariv-primary, #422ad5); color: var(--lariv-primary-content, #e0e7ff); }
/* Token colors for every language. Highlighter classes are joined, so a language with
   its own style can add classes to the same span. These selectors are more specific than
   that style and take precedence, which keeps one palette across languages. */
[part="control"] .tok-keyword, [part="control"] .tok-operator, [part="control"] .tok-invalid { color: #cf222e; }
[part="control"] .tok-string, [part="control"] .tok-string2, [part="control"] .tok-link, [part="control"] .tok-url { color: #0a3069; }
[part="control"] .tok-number, [part="control"] .tok-bool, [part="control"] .tok-atom, [part="control"] .tok-propertyName, [part="control"] .tok-heading { color: #0550ae; }
[part="control"] .tok-typeName, [part="control"] .tok-className { color: #116329; }
[part="control"] .tok-meta { color: #8250df; }
[part="control"] .tok-comment { color: #6e7781; font-style: italic; }
[part="control"] .tok-emphasis { font-style: italic; }
[part="control"] .tok-strong, [part="control"] .tok-heading { font-weight: 700; }
[part="control"] .tok-link, [part="control"] .tok-url, [part="control"] .tok-invalid { text-decoration: underline; }
:host-context([data-theme="dark"]) [part="control"] .tok-keyword, :host-context([data-theme="dark"]) [part="control"] .tok-operator, :host-context([data-theme="dark"]) [part="control"] .tok-invalid { color: #ff7b72; }
:host-context([data-theme="dark"]) [part="control"] .tok-string, :host-context([data-theme="dark"]) [part="control"] .tok-string2, :host-context([data-theme="dark"]) [part="control"] .tok-link, :host-context([data-theme="dark"]) [part="control"] .tok-url { color: #a5d6ff; }
:host-context([data-theme="dark"]) [part="control"] .tok-number, :host-context([data-theme="dark"]) [part="control"] .tok-bool, :host-context([data-theme="dark"]) [part="control"] .tok-atom, :host-context([data-theme="dark"]) [part="control"] .tok-propertyName, :host-context([data-theme="dark"]) [part="control"] .tok-heading { color: #79c0ff; }
:host-context([data-theme="dark"]) [part="control"] .tok-typeName, :host-context([data-theme="dark"]) [part="control"] .tok-className { color: #7ee787; }
:host-context([data-theme="dark"]) [part="control"] .tok-meta { color: #d2a8ff; }
:host-context([data-theme="dark"]) [part="control"] .tok-comment { color: #8b949e; }
</style>`;

export class LarivInputCodeTextarea extends HTMLElement {
  static formAssociated = true;
  static observedAttributes = ["disabled", "language", "required"];

  constructor() {
    super();
    this.internals_ = this.attachInternals();
    this.attachShadow({ mode: "open" });
    this.readOnly_ = new Compartment();
    this.language_ = new Compartment();
    this.languageRequest_ = 0;
    this.view_ = null;
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `${hostStyle}<label part="label" id="label"></label><div part="control"></div>`;
    const label = this.shadowRoot.querySelector('[part="label"]');
    const labelText = this.getAttribute("label") || "";
    if (label) label.textContent = labelText;
    const placeholderText = this.getAttribute("placeholder") || "";
    const contentAttrs = {};
    if (labelText) contentAttrs["aria-labelledby"] = "label";
    else contentAttrs["aria-label"] = placeholderText || "Text";
    if (this.hasAttribute("required")) contentAttrs["aria-required"] = "true";

    const extensions = [
      history(),
      drawSelection(),
      EditorView.lineWrapping,
      lineNumbers(),
      foldGutter(),
      keymap.of([
        { key: "Enter", run: insertNewlineAndIndent },
        ...standardKeymap,
        ...historyKeymap,
        ...foldKeymap,
      ]),
      syntaxHighlighting(classHighlighter),
      autocompletion(),
      this.readOnly_.of(readOnlyExtensions(this.hasAttribute("disabled"))),
      this.language_.of([]),
      EditorView.updateListener.of((update) => {
        if (!update.docChanged) return;
        this.internals_.setFormValue(update.state.doc.toString());
        this.#syncValidity();
        this.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
      }),
      EditorView.contentAttributes.of(contentAttrs),
    ];
    if (placeholderText) extensions.push(placeholder(placeholderText));

    const doc = this.getAttribute("value") || "";
    const parent = this.shadowRoot.querySelector('[part="control"]');
    this.view_ = new EditorView({
      parent,
      root: this.shadowRoot,
      state: EditorState.create({ doc, extensions }),
    });
    this.internals_.setFormValue(doc);
    this.#syncValidity();
    this.#applyLanguage();
  }

  attributeChangedCallback(name) {
    if (!this.view_) return;
    if (name === "disabled") {
      this.view_.dispatch({
        effects: this.readOnly_.reconfigure(readOnlyExtensions(this.hasAttribute("disabled"))),
      });
    } else if (name === "language") {
      this.#applyLanguage();
    } else if (name === "required") {
      this.#syncValidity();
    }
  }

  // Installs the language named by the attribute. A registered language applies at once.
  // Any other name loads its module first. Unknown or failed names fall back to plain text.
  #applyLanguage() {
    const name = this.getAttribute("language") || "";
    const request = ++this.languageRequest_;
    const install = (factory) => {
      // Skip stale results, for example after the attribute changed during a load.
      if (request !== this.languageRequest_ || !this.view_) return;
      const extensions = factory ? factory() : [];
      this.view_.dispatch({ effects: this.language_.reconfigure(extensions) });
    };
    if (!name) {
      install(null);
      return;
    }
    const factory = findCodeLanguage(name);
    if (factory) {
      install(factory);
      return;
    }
    loadCodeLanguage(name).then(install);
  }

  #syncValidity() {
    if (!this.view_) return;
    const empty = this.view_.state.doc.length === 0;
    if (this.hasAttribute("required") && empty) {
      this.internals_.setValidity({ valueMissing: true }, "Please fill out this field.", this.view_.contentDOM);
    } else {
      this.internals_.setValidity({});
    }
  }

  get value() {
    if (this.view_) return this.view_.state.doc.toString();
    return this.getAttribute("value") || "";
  }

  set value(v) {
    const next = String(v ?? "");
    this.setAttribute("value", next);
    if (!this.view_) return;
    if (this.view_.state.doc.toString() === next) return;
    this.view_.dispatch({
      changes: { from: 0, to: this.view_.state.doc.length, insert: next },
      selection: { anchor: next.length },
    });
  }
}

if (!customElements.get("lariv-input-code-textarea")) customElements.define("lariv-input-code-textarea", LarivInputCodeTextarea);
