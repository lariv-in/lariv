import {
  cursorCharLeft,
  cursorCharRight,
  cursorGroupLeft,
  cursorGroupRight,
  cursorLineBoundaryBackward,
  cursorLineBoundaryForward,
  deleteCharBackward,
  deleteCharForward,
  deleteGroupBackward,
  deleteGroupForward,
  history,
  historyKeymap,
  selectAll,
  selectCharLeft,
  selectCharRight,
  selectGroupLeft,
  selectGroupRight,
  selectLineBoundaryBackward,
  selectLineBoundaryForward,
} from "@codemirror/commands";
import { Compartment, EditorState } from "@codemirror/state";
import { drawSelection, EditorView, keymap, placeholder } from "@codemirror/view";
import { loadCodeLanguage } from "./lariv-input-code-textarea.js";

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

const preventNewlines = EditorState.transactionFilter.of((tr) => (tr.newDoc.lines > 1 ? [] : tr));

function singleLine(value) {
  return String(value ?? "").replace(/[\r\n]+/g, " ");
}

function readSchema(raw) {
  if (!raw) return { fields: [] };
  try {
    const parsed = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object" || !Array.isArray(parsed.fields)) return { fields: [] };
    return parsed;
  } catch {
    return { fields: [] };
  }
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
[part="control"] { width: 100%; box-sizing: border-box; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent); border-radius: 0.25rem; background: var(--lariv-base-100, #fff); color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); font: inherit; font-size: 0.875rem; font-weight: 700; height: 2.5rem; box-shadow: 0 1px 0 color-mix(in srgb, var(--lariv-base-content, #18181b) 2%, transparent) inset, 0 -1px 0 rgb(255 255 255 / 0.1) inset; overflow: visible; }
:host-context([data-theme="dark"]) [part="control"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); background: var(--lariv-base-100, #1d232a); color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent); }
[part="control"]:focus-within { outline: 2px solid var(--lariv-primary, #422ad5); outline-offset: 2px; }
:host-context([data-theme="dark"]) [part="control"]:focus-within { outline-color: var(--lariv-primary, #661ae6); }
[part="control"] .cm-editor { height: 100%; background: transparent; color: inherit; }
[part="control"] .cm-editor.cm-focused { outline: none; }
[part="control"] .cm-scroller { overflow-x: auto; overflow-y: hidden; font-family: Satoshi, sans-serif; line-height: calc(2.5rem - 2px); }
[part="control"] .cm-content { padding: 0 0.75rem; caret-color: currentColor; font-family: inherit; font-size: 0.875rem; font-weight: 700; }
[part="control"] .cm-line { padding: 0; }
[part="control"] .cm-gutters { display: none; }
[part="control"] .cm-placeholder { color: color-mix(in srgb, var(--lariv-base-content, #18181b) 40%, transparent); font-weight: 700; }
:host-context([data-theme="dark"]) [part="control"] .cm-placeholder { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 40%, transparent); }
.cm-field { color: #0550ae; }
.cm-operator { color: #cf222e; }
.cm-string { color: #0a3069; }
.cm-number { color: #116329; }
:host-context([data-theme="dark"]) .cm-field { color: #79c0ff; }
:host-context([data-theme="dark"]) .cm-operator { color: #ff7b72; }
:host-context([data-theme="dark"]) .cm-string { color: #a5d6ff; }
:host-context([data-theme="dark"]) .cm-number { color: #7ee787; }
.cm-tooltip { z-index: 30; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent); border-radius: 0.25rem; background: var(--lariv-base-100, #fff); color: var(--lariv-base-content, #18181b); font-family: Satoshi, sans-serif; font-size: 0.875rem; }
:host-context([data-theme="dark"]) .cm-tooltip { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); background: var(--lariv-base-100, #1d232a); color: var(--lariv-base-content, #a6adbb); }
.cm-tooltip-autocomplete ul li[aria-selected] { background: var(--lariv-primary, #422ad5); color: var(--lariv-primary-content, #e0e7ff); }
</style>`;

export class LarivCodemirrorSingleline extends HTMLElement {
  static formAssociated = true;
  static observedAttributes = ["disabled"];

  constructor() {
    super();
    this.internals_ = this.attachInternals();
    this.attachShadow({ mode: "open" });
    this.readOnly_ = new Compartment();
    this.language_ = new Compartment();
    this.view_ = null;
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `${hostStyle}<label part="label" id="label"></label><div part="control"></div>`;
    const label = this.shadowRoot.querySelector('[part="label"]');
    const labelText = this.getAttribute("label") || "";
    if (label) label.textContent = labelText;
    const placeholderText = this.getAttribute("placeholder") || "";
    const contentAttrs = { spellcheck: "false", autocapitalize: "off", enterkeyhint: "search" };
    if (labelText) contentAttrs["aria-labelledby"] = "label";
    else contentAttrs["aria-label"] = placeholderText || "Filter";
    if (this.hasAttribute("required")) contentAttrs["aria-required"] = "true";

    const submit = (view) => {
      const text = view.state.doc.toString();
      this.internals_.setFormValue(text);
      this.dispatchEvent(new CustomEvent("lariv-codemirror-singleline-submit", { bubbles: true, detail: text }));
      const form = this.internals_.form;
      if (form) form.requestSubmit();
      return true;
    };
    const extensions = [
      preventNewlines,
      EditorView.domEventHandlers({
        // Mobile soft keyboards often send beforeinput instead of keydown Enter.
        beforeinput(event, view) {
          if (
            event.inputType === "insertParagraph" ||
            event.inputType === "insertLineBreak" ||
            (event.inputType === "insertText" && (event.data === "\n" || event.data === "\r\n" || event.data === "\r"))
          ) {
            event.preventDefault();
            submit(view);
            return true;
          }
          return false;
        },
      }),
      drawSelection(),
      history(),
      keymap.of([
        { key: "Enter", run: submit },
        { key: "ArrowUp", run: () => true },
        { key: "ArrowDown", run: () => true },
        { key: "ArrowLeft", run: cursorCharLeft, shift: selectCharLeft },
        { key: "ArrowRight", run: cursorCharRight, shift: selectCharRight },
        { key: "Home", run: cursorLineBoundaryBackward, shift: selectLineBoundaryBackward },
        { key: "End", run: cursorLineBoundaryForward, shift: selectLineBoundaryForward },
        { key: "Mod-ArrowLeft", run: cursorLineBoundaryBackward, shift: selectLineBoundaryBackward },
        { key: "Mod-ArrowRight", run: cursorLineBoundaryForward, shift: selectLineBoundaryForward },
        { key: "Alt-ArrowLeft", mac: "Ctrl-ArrowLeft", run: cursorGroupLeft, shift: selectGroupLeft },
        { key: "Alt-ArrowRight", mac: "Ctrl-ArrowRight", run: cursorGroupRight, shift: selectGroupRight },
        { key: "Mod-a", run: selectAll },
        { key: "Backspace", run: deleteCharBackward, shift: deleteCharBackward },
        { key: "Delete", run: deleteCharForward },
        { key: "Mod-Backspace", mac: "Alt-Backspace", run: deleteGroupBackward },
        { key: "Mod-Delete", mac: "Alt-Delete", run: deleteGroupForward },
        ...historyKeymap,
      ]),
      this.readOnly_.of(readOnlyExtensions(this.hasAttribute("disabled"))),
      EditorView.updateListener.of((update) => {
        if (update.docChanged) this.internals_.setFormValue(update.state.doc.toString());
      }),
      EditorView.contentAttributes.of(contentAttrs),
      this.language_.of([]),
    ];
    if (placeholderText) extensions.push(placeholder(placeholderText));

    const doc = singleLine(this.getAttribute("value") || "");
    const parent = this.shadowRoot.querySelector('[part="control"]');
    this.view_ = new EditorView({
      parent,
      root: this.shadowRoot,
      state: EditorState.create({ doc, extensions }),
    });
    this.internals_.setFormValue(doc);
    this.#loadLanguage();
  }

  // Languages load on demand, so the editor opens plain and the language is added once its
  // module has been evaluated. Stale results are dropped if the attribute changed meanwhile.
  #loadLanguage() {
    const name = this.getAttribute("language") || "";
    if (!name) return;
    loadCodeLanguage(name).then((factory) => {
      if (!factory || !this.view_ || this.getAttribute("language") !== name) return;
      const schema = readSchema(this.getAttribute("schema"));
      this.view_.dispatch({ effects: this.language_.reconfigure(factory({ schema })) });
    });
  }

  attributeChangedCallback(name) {
    if (name !== "disabled" || !this.view_) return;
    this.view_.dispatch({
      effects: this.readOnly_.reconfigure(readOnlyExtensions(this.hasAttribute("disabled"))),
    });
  }

  get value() {
    if (this.view_) return this.view_.state.doc.toString();
    return this.getAttribute("value") || "";
  }

  set value(v) {
    const next = singleLine(v);
    this.setAttribute("value", next);
    if (!this.view_) return;
    if (this.view_.state.doc.toString() === next) return;
    this.view_.dispatch({
      changes: { from: 0, to: this.view_.state.doc.length, insert: next },
      selection: { anchor: next.length },
    });
  }
}

if (!customElements.get("lariv-codemirror-singleline")) customElements.define("lariv-codemirror-singleline", LarivCodemirrorSingleline);
