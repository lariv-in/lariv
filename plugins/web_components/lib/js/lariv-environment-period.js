import { setEnvironmentValues } from "./lariv-environment.js";
import "./lariv-input-month.js";
import "./lariv-input-select.js";

const MODE_OPTIONS = [
  ["", "All time"],
  ["month", "Calendar Month"],
  ["calendar_year", "Calendar Year"],
  ["financial_year", "Financial Year"],
  ["calendar_quarter", "Calendar Quarter"],
  ["financial_quarter", "Financial Quarter"],
];

function parseChoices(raw) {
  if (!raw) return [];
  try {
    const data = JSON.parse(raw);
    return Array.isArray(data) ? data : [];
  } catch {
    return [];
  }
}

function appendOptions(select, options, selected) {
  for (const item of options) {
    const opt = document.createElement("option");
    if (Array.isArray(item)) {
      opt.value = String(item[0] ?? "");
      opt.textContent = String(item[1] ?? item[0] ?? "");
    } else if (item && typeof item === "object") {
      opt.value = String(item.value ?? "");
      opt.textContent = String(item.label ?? item.value ?? "");
    } else {
      opt.value = String(item ?? "");
      opt.textContent = String(item ?? "");
    }
    if (selected && opt.value === selected) opt.selected = true;
    select.append(opt);
  }
}

class LarivEnvironmentPeriod extends HTMLElement {
  #initializing = false;
  #prefix = "";
  #modeEl = null;
  #pickers = {};
  #filterHost = null;
  #onClearClick = (e) => {
    const btn = e.target.closest?.("[data-period-clear]");
    if (!btn) return;
    e.preventDefault();
    e.stopPropagation();
    this.#applyClear();
  };

  connectedCallback() {
    this.#filterHost = this.closest("lariv-table-button-filter") || this;
    this.#filterHost.addEventListener("click", this.#onClearClick);
    if (this.childElementCount > 0) return;

    this.#prefix = (this.getAttribute("prefix") || "").trim();
    const initialMode = (this.getAttribute("mode") || "").trim();
    const initialValues = {
      month: (this.getAttribute("month") || "").trim(),
      calendar_year: (this.getAttribute("calendar-year") || "").trim(),
      financial_year: (this.getAttribute("financial-year") || "").trim(),
      calendar_quarter: (this.getAttribute("calendar-quarter") || "").trim(),
      financial_quarter: (this.getAttribute("financial-quarter") || "").trim(),
    };

    this.style.display = "flex";
    this.style.flexDirection = "column";
    this.style.gap = "0.625rem";

    this.#initializing = true;

    const modeSelect = document.createElement("lariv-environment");
    modeSelect.setAttribute("label", "Period Type");
    modeSelect.setAttribute("value", initialMode);
    appendOptions(modeSelect, MODE_OPTIONS, initialMode);
    this.append(modeSelect);
    this.#modeEl = modeSelect;

    const monthInput = document.createElement("lariv-input-month");
    monthInput.setAttribute("label", "Month");
    monthInput.setAttribute("placeholder", "YYYY-MM");
    if (initialValues.month) monthInput.setAttribute("value", initialValues.month);
    this.append(monthInput);

    const calYearSelect = this.#makeSelect("Calendar Year", "Select year…", parseChoices(this.getAttribute("calendar-years")), initialValues.calendar_year);
    const finYearSelect = this.#makeSelect("Financial Year", "Select financial year…", parseChoices(this.getAttribute("financial-years")), initialValues.financial_year);
    const calQSelect = this.#makeSelect("Calendar Quarter", "Select quarter…", parseChoices(this.getAttribute("calendar-quarters")), initialValues.calendar_quarter);
    const finQSelect = this.#makeSelect("Financial Quarter", "Select financial quarter…", parseChoices(this.getAttribute("financial-quarters")), initialValues.financial_quarter);

    this.#pickers = {
      month: monthInput,
      calendar_year: calYearSelect,
      financial_year: finYearSelect,
      calendar_quarter: calQSelect,
      financial_quarter: finQSelect,
    };

    this.#updateVisibility(initialMode);
    this.#initializing = false;

    modeSelect.addEventListener("lariv-selection-changed", (e) => {
      if (this.#initializing) return;
      const mode = String(e.detail?.value ?? modeSelect.value ?? "").trim();
      this.#updateVisibility(mode);
      if (!mode) {
        this.#commit({ [this.#modeKey()]: "" });
        return;
      }
      const val = this.#pickerValue(mode);
      if (val) {
        this.#commit({ [this.#modeKey()]: mode, [this.#valueKey(mode)]: val });
      }
    });

    monthInput.addEventListener("change", () => {
      if (this.#initializing) return;
      const val = String(monthInput.value ?? "").trim();
      if (!val) {
        this.#commit({ [this.#modeKey()]: "", [this.#valueKey("month")]: "" });
        return;
      }
      this.#commit({ [this.#modeKey()]: "month", [this.#valueKey("month")]: val });
    });

    for (const mode of ["calendar_year", "financial_year", "calendar_quarter", "financial_quarter"]) {
      const el = this.#pickers[mode];
      el.addEventListener("lariv-selection-changed", (e) => {
        if (this.#initializing) return;
        const val = String(e.detail?.value ?? el.value ?? "").trim();
        if (!val) {
          this.#commit({ [this.#modeKey()]: "", [this.#valueKey(mode)]: "" });
          return;
        }
        this.#commit({ [this.#modeKey()]: mode, [this.#valueKey(mode)]: val });
      });
    }
  }

  disconnectedCallback() {
    this.#filterHost?.removeEventListener("click", this.#onClearClick);
    this.#filterHost = null;
  }

  #makeSelect(label, placeholder, options, selected) {
    const sel = document.createElement("lariv-input-select");
    sel.setAttribute("label", label);
    sel.setAttribute("placeholder", placeholder);
    if (selected) sel.setAttribute("value", selected);
    appendOptions(sel, options, selected);
    this.append(sel);
    return sel;
  }

  #modeKey() {
    return this.#prefix ? `${this.#prefix}_period_mode` : "period_mode";
  }

  #valueKey(mode) {
    return this.#prefix ? `${this.#prefix}_period_${mode}` : `period_${mode}`;
  }

  #pickerValue(mode) {
    return String(this.#pickers[mode]?.value ?? this.#pickers[mode]?.getAttribute("value") ?? "").trim();
  }

  #updateVisibility(mode) {
    for (const [k, el] of Object.entries(this.#pickers)) {
      el.hidden = k !== mode;
    }
  }

  #applyClear() {
    this.#initializing = true;
    if (this.#modeEl) this.#modeEl.value = "";
    this.#updateVisibility("");
    this.#initializing = false;
    this.#commit({ [this.#modeKey()]: "" });
  }

  async #commit(patch) {
    const env = setEnvironmentValues(patch);
    this.dispatchEvent(new CustomEvent("lariv-environment-changed", {
      bubbles: true,
      composed: true,
      detail: { patch, env },
    }));
    const form = this.closest("lariv-form");
    if (form) {
      if (!form.shadowRoot?.querySelector("form")) {
        await customElements.whenDefined("lariv-form");
        await Promise.resolve();
      }
      form.shadowRoot?.querySelector("form")?.requestSubmit();
      return;
    }
    location.reload();
  }
}

if (!customElements.get("lariv-environment-period")) customElements.define("lariv-environment-period", LarivEnvironmentPeriod);
