import { LarivInputText } from "./lariv-input-text.js";

const chevron = (color) => `url("data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none" stroke="${color}" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M6 8l4 4 4-4"/></svg>`)}")`;

export class LarivInputSelect extends LarivInputText {
  #selected = "";
  #highlight = 0;
  #onDoc = null;

  listStyle() {
    return `:host { position: relative; }
[part="list"] { position: absolute; z-index: 20; left: 0; right: 0; top: 100%; margin: 0.25rem 0 0; padding: 0.25rem; list-style: none; max-height: 15rem; overflow: auto; font-size: 0.875rem; font-weight: 700; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #1f2937) 20%, transparent); border-radius: 0.5rem; background: var(--lariv-base-100, #fff); box-shadow: 0 8px 16px rgb(0 0 0 / 0.08); }
:host-context([data-theme="dark"]) [part="list"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); background: var(--lariv-base-100, #1d232a); }
[part="list"][hidden] { display: none; }
[part="option"] { display: flex; flex-direction: column; align-items: flex-start; gap: 0.125rem; width: 100%; text-align: start; border: 0; background: transparent; color: inherit; font: inherit; padding: 0.5rem 0.75rem; border-radius: 0.25rem; cursor: pointer; }
[part="option-description"] { font-size: 0.75rem; font-weight: 400; line-height: 1.25; opacity: 0.65; }
[part="option"][data-active], [part="option"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #1f2937) 10%, transparent); }`;
  }

  controlStyle() {
    return `${this.listStyle()}
[part="control"] { cursor: pointer; caret-color: transparent; padding-inline-end: 2.25rem; background-image: ${chevron("#18181b")}; background-repeat: no-repeat; background-position: right 0.75rem center; background-size: 1rem; }
:host-context([data-theme="dark"]) [part="control"] { cursor: pointer; caret-color: transparent; padding-inline-end: 2.25rem; background-image: ${chevron("#a6adbb")}; background-repeat: no-repeat; background-position: right 0.75rem center; background-size: 1rem; }`;
  }

  formValueFor() {
    return this.#selected || null;
  }

  connectedCallback() {
    const first = this.shadowRoot.childElementCount === 0;
    if (first) {
      if (this.hasAttribute("value")) this.#selected = this.getAttribute("value") || "";
      else this.#selected = this.querySelector("option[selected]")?.value || "";
    }
    super.connectedCallback();
    if (!first) {
      if (this.#onDoc) document.addEventListener("pointerdown", this.#onDoc);
      return;
    }

    const list = document.createElement("ul");
    list.setAttribute("part", "list");
    list.id = "choices";
    list.hidden = true;
    list.setAttribute("role", "listbox");
    this.shadowRoot.append(list);

    const control = this.shadowRoot.querySelector('[part="control"]');
    control.setAttribute("role", "combobox");
    control.setAttribute("aria-haspopup", "listbox");
    control.setAttribute("aria-controls", "choices");
    control.readOnly = true;
    control.autocomplete = "off";
    const named = this.getAttribute("aria-label");
    if (named) control.setAttribute("aria-label", named);
    const initial = this.#selected
      ? (this.getAttribute("display") || this.#labelFor(this.#selected))
      : this.#labelFor("");
    if (initial) control.value = initial;
    this.toggleAttribute("data-has-value", !!this.#selected);
    control.addEventListener("pointerdown", () => this.#openList());
    control.addEventListener("focus", () => this.#openList());
    control.addEventListener("input", () => this.#syncQuery(), true);
    control.addEventListener("keydown", (e) => this.#onKey(e));
    this.#onDoc = (e) => {
      if (!e.composedPath().includes(this)) this.#close();
    };
    document.addEventListener("pointerdown", this.#onDoc);
  }

  disconnectedCallback() {
    if (this.#onDoc) document.removeEventListener("pointerdown", this.#onDoc);
  }

  get value() {
    return this.#selected;
  }

  set value(v) {
    const next = v == null ? "" : String(v);
    const changed = next !== this.#selected;
    this.#selected = next;
    const control = this.shadowRoot?.querySelector('[part="control"]');
    const label = next
      ? (this.getAttribute("display") || this.#labelFor(next))
      : this.#labelFor("");
    if (control) control.value = label;
    if (next) this.setAttribute("value", next);
    else this.removeAttribute("value");
    this.toggleAttribute("data-has-value", !!next);
    this.internals_?.setFormValue(next || null);
    if (!changed) return;
    this.dispatchEvent(new CustomEvent("lariv-selection-changed", {
      bubbles: true,
      detail: {
        name: this.getAttribute("name"),
        value: next,
        display: next ? (this.getAttribute("display") || label) : "",
      },
    }));
  }

  choices() {
    const found = [];
    const raw = this.getAttribute("choices");
    if (raw) {
      try {
        const data = JSON.parse(raw);
        if (Array.isArray(data)) {
          for (const item of data) {
            if (Array.isArray(item)) {
              found.push({
                value: String(item[0] ?? ""),
                label: String(item[1] ?? item[0] ?? ""),
                description: String(item[2] ?? ""),
              });
            } else if (item && typeof item === "object") {
              found.push({
                value: String(item.value ?? item.key ?? item.Key ?? ""),
                label: String(item.label ?? item.Value ?? item.value ?? ""),
                description: String(item.description ?? ""),
              });
            } else {
              found.push({ value: String(item), label: String(item), description: "" });
            }
          }
        }
      } catch {
        /* choices stay limited to option children */
      }
    }
    for (const option of this.querySelectorAll("option")) {
      found.push({
        value: option.value,
        label: option.textContent || option.value,
        description: option.getAttribute("description") || "",
      });
    }
    return found;
  }

  matchingChoices() {
    return this.choices();
  }

  #labelFor(value) {
    return this.choices().find((choice) => choice.value === value)?.label || "";
  }

  #syncQuery() {
    const control = this.shadowRoot.querySelector('[part="control"]');
    const label = this.#selected ? (this.getAttribute("display") || this.#labelFor(this.#selected)) : "";
    if (control.value !== label) {
      this.#selected = "";
      this.removeAttribute("value");
      this.toggleAttribute("data-has-value", false);
    }
    // Typing narrows the choices, so the first match is the one to highlight.
    this.#highlight = 0;
    this.#renderList(true);
  }

  // Opens the list with the highlight on the current selection, or the first choice when nothing is selected.
  #openList() {
    const matches = this.matchingChoices();
    const index = matches.findIndex((choice) => choice.value === this.#selected);
    this.#highlight = index >= 0 ? index : 0;
    this.#renderList(true);
  }

  refreshMatches() {
    this.#highlight = 0;
    this.#renderList(true);
  }

  #renderList(open) {
    const list = this.shadowRoot.querySelector('[part="list"]');
    const control = this.shadowRoot.querySelector('[part="control"]');
    const matches = this.matchingChoices();
    const footer = typeof this.listFooter === "function" ? this.listFooter() : null;
    list.replaceChildren();
    if (!open || (!matches.length && !footer)) {
      list.hidden = true;
      control.setAttribute("aria-expanded", "false");
      return;
    }
    if (this.#highlight >= matches.length) this.#highlight = 0;
    matches.forEach((choice, idx) => {
      const item = document.createElement("li");
      const button = document.createElement("button");
      button.type = "button";
      button.setAttribute("part", "option");
      const label = document.createElement("span");
      label.setAttribute("part", "option-label");
      label.textContent = choice.label;
      button.append(label);
      const description = choice.description.trim();
      if (description) {
        const subtitle = document.createElement("span");
        subtitle.setAttribute("part", "option-description");
        subtitle.textContent = description;
        button.append(subtitle);
      }
      if (idx === this.#highlight) button.setAttribute("data-active", "");
      button.addEventListener("mousedown", (e) => {
        e.preventDefault();
      });
      button.addEventListener("click", (e) => {
        e.stopPropagation();
        this.#choose(choice);
      });
      item.append(button);
      list.append(item);
    });
    if (footer) list.append(footer);
    list.hidden = false;
    control.setAttribute("aria-expanded", "true");
  }

  #choose(choice) {
    this.setAttribute("display", choice.label);
    this.value = choice.value;
    this.#close();
    this.onChoose?.(choice);
  }

  #close() {
    const list = this.shadowRoot?.querySelector('[part="list"]');
    const control = this.shadowRoot?.querySelector('[part="control"]');
    if (list) list.hidden = true;
    if (control) control.setAttribute("aria-expanded", "false");
  }

  #onKey(e) {
    const matches = this.matchingChoices();
    const isOpen = !this.shadowRoot.querySelector('[part="list"]').hidden;
    if ((e.key === "ArrowDown" || e.key === "ArrowUp") && !isOpen) {
      e.preventDefault();
      this.#openList();
    } else if (e.key === "ArrowDown") {
      e.preventDefault();
      this.#highlight = matches.length ? (this.#highlight + 1) % matches.length : 0;
      this.#renderList(true);
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      this.#highlight = matches.length ? (this.#highlight - 1 + matches.length) % matches.length : 0;
      this.#renderList(true);
    } else if (e.key === "Enter" && isOpen && matches.length) {
      e.preventDefault();
      this.#choose(matches[Math.min(this.#highlight, matches.length - 1)]);
    } else if (e.key === "Escape" && isOpen) {
      e.preventDefault();
      e.stopPropagation();
      this.#close();
    }
  }
}

if (!customElements.get("lariv-input-select")) customElements.define("lariv-input-select", LarivInputSelect);
