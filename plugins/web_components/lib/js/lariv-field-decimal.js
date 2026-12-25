import { LarivFieldText } from "./lariv-field-text.js";

const STRING_OPTIONS = [
  ["locale-matcher", "localeMatcher"],
  ["numbering-system", "numberingSystem"],
  ["style", "style"],
  ["currency", "currency"],
  ["currency-display", "currencyDisplay"],
  ["currency-sign", "currencySign"],
  ["unit", "unit"],
  ["unit-display", "unitDisplay"],
  ["rounding-priority", "roundingPriority"],
  ["rounding-mode", "roundingMode"],
  ["trailing-zero-display", "trailingZeroDisplay"],
  ["notation", "notation"],
  ["compact-display", "compactDisplay"],
  ["sign-display", "signDisplay"],
];

const INT_OPTIONS = [
  ["minimum-integer-digits", "minimumIntegerDigits"],
  ["minimum-fraction-digits", "minimumFractionDigits"],
  ["maximum-fraction-digits", "maximumFractionDigits"],
  ["minimum-significant-digits", "minimumSignificantDigits"],
  ["maximum-significant-digits", "maximumSignificantDigits"],
  ["rounding-increment", "roundingIncrement"],
];

const NUMERIC_RE = /^[+-]?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?$/;

export class LarivFieldDecimal extends LarivFieldText {
  static observedAttributes = [
    "label",
    "value",
    "locale",
    "inline",
    "use-grouping",
    ...STRING_OPTIONS.map(([attr]) => attr),
    ...INT_OPTIONS.map(([attr]) => attr),
  ];

  #valueEl = null;
  #raw = "";

  fieldStyle() {
    return `${super.fieldStyle()}
:host(:not([label])), :host([label=""]), :host([inline]) { display: inline; padding-bottom: 0; }
:host(:not([label])) [part="label"], :host([label=""]) [part="label"], :host([inline]) [part="label"] { display: none; }
:host(:not([label])) [part="body"], :host([label=""]) [part="body"], :host([inline]) [part="body"] { display: inline; }
[part="value"] { font-variant-numeric: tabular-nums; }`;
  }

  decorateBody(body) {
    body.textContent = "";
    const valueEl = document.createElement("span");
    valueEl.setAttribute("part", "value");
    const slot = document.createElement("slot");
    slot.hidden = true;
    slot.addEventListener("slotchange", () => this.#render());
    body.append(valueEl, slot);
    this.#valueEl = valueEl;
    this.shadowRoot.addEventListener("copy", (e) => this.#handleCopy(e));
    this.#render();
  }

  attributeChangedCallback(name) {
    if (!this.shadowRoot || this.shadowRoot.childElementCount === 0) return;
    if (name === "label") {
      const label = this.shadowRoot.querySelector('[part="label"]');
      if (label) label.textContent = this.getAttribute("label") || "";
      return;
    }
    this.#render();
  }

  #resolveLocales() {
    const attr = (this.getAttribute("locale") || "").trim();
    if (attr) {
      const parts = attr.split(",").map((s) => s.trim()).filter(Boolean);
      if (parts.length === 1) return parts[0];
      if (parts.length > 1) return parts;
    }
    return undefined;
  }

  #buildOptions() {
    const opts = {};

    for (const [attr, key] of STRING_OPTIONS) {
      const val = (this.getAttribute(attr) || "").trim();
      if (val) opts[key] = val;
    }

    for (const [attr, key] of INT_OPTIONS) {
      if (!this.hasAttribute(attr)) continue;
      const raw = (this.getAttribute(attr) || "").trim();
      if (!raw) continue;
      const n = Number.parseInt(raw, 10);
      if (Number.isFinite(n)) opts[key] = n;
    }

    if (this.hasAttribute("use-grouping")) {
      const raw = (this.getAttribute("use-grouping") || "").trim().toLowerCase();
      if (raw === "" || raw === "true") {
        opts.useGrouping = true;
      } else if (raw === "false") {
        opts.useGrouping = false;
      } else {
        opts.useGrouping = this.getAttribute("use-grouping").trim();
      }
    }

    if (!opts.style) {
      if (opts.currency) {
        opts.style = "currency";
      } else if (opts.unit) {
        opts.style = "unit";
      }
    }

    return opts;
  }

  #format(raw) {
    const locales = this.#resolveLocales();
    const opts = this.#buildOptions();
    const isCurrency = opts.style === "currency" && Boolean(opts.currency);
    const currencyRaw = opts.currency;

    if (isCurrency && /^[a-zA-Z]{3}$/.test(currencyRaw)) {
      opts.currency = currencyRaw.toUpperCase();
    }

    try {
      return new Intl.NumberFormat(locales, opts).format(raw);
    } catch {
      if (isCurrency) {
        const fallbackOpts = { ...opts, style: "decimal" };
        delete fallbackOpts.currency;
        delete fallbackOpts.currencyDisplay;
        delete fallbackOpts.currencySign;
        try {
          const num = new Intl.NumberFormat(locales, fallbackOpts).format(raw);
          return `${currencyRaw} ${num}`;
        } catch {
          return `${currencyRaw} ${raw}`;
        }
      }
      try {
        return new Intl.NumberFormat(locales).format(raw);
      } catch {
        return raw;
      }
    }
  }

  #isSelectionWithinValue() {
    if (!this.#valueEl) return false;
    const sel = document.getSelection?.();
    if (!sel) return false;
    const selectedText = sel.toString().trim();
    const displayedText = (this.#valueEl.textContent || "").trim();
    if (typeof sel.getComposedRanges === "function") {
      const ranges = sel.getComposedRanges({ shadowRoots: [this.shadowRoot] });
      if (ranges.length !== 1) return false;
      const range = ranges[0];
      if (range.collapsed) return false;
      if (this.#valueEl.contains(range.startContainer) && this.#valueEl.contains(range.endContainer)) {
        return true;
      }
      return Boolean(selectedText) && selectedText === displayedText;
    }
    if (sel.rangeCount !== 1 || sel.isCollapsed) return false;
    const range = sel.getRangeAt(0);
    if (this.#valueEl.contains(range.startContainer) && this.#valueEl.contains(range.endContainer)) {
      return true;
    }
    if (range.startContainer === this && range.endContainer === this) {
      return Boolean(selectedText) && selectedText === displayedText;
    }
    return false;
  }

  #handleCopy(event) {
    if (!this.#raw || !event.clipboardData || !this.#isSelectionWithinValue()) return;
    event.clipboardData.setData("text/plain", this.#raw);
    event.preventDefault();
  }

  #render() {
    if (!this.#valueEl) return;
    const raw = (this.getAttribute("value") ?? this.textContent ?? "").trim();
    if (!raw || !NUMERIC_RE.test(raw)) {
      this.#raw = "";
      this.#valueEl.textContent = raw;
      return;
    }
    this.#raw = raw;
    this.#valueEl.textContent = this.#format(raw);
  }
}

if (!customElements.get("lariv-field-decimal")) customElements.define("lariv-field-decimal", LarivFieldDecimal);
