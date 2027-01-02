export class LarivInputSalaryStructure extends HTMLElement {
  static formAssociated = true;

  #sections = [];
  #root = null;

  constructor() {
    super();
    this.internals_ = this.attachInternals();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host {
  display: block;
  margin-block: 0.5rem;
  color: var(--lariv-color-0-text);
  font: inherit;
  font-family: Satoshi, sans-serif;
}
[part="label"] {
  display: block;
  font-size: 0.875rem;
  font-weight: 700;
  margin-bottom: 0.5rem;
  color: inherit;
}
[part="sections"] {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}
.section {
  border: 1px solid var(--lariv-color-3);
  border-radius: 0.375rem;
  background: var(--lariv-color-1);
  color: var(--lariv-color-1-text);
  padding: 0.75rem;
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}
.section-header {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
  align-items: flex-end;
}
.rows {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}
.row {
  display: grid;
  grid-template-columns: minmax(10rem, 1.2fr) minmax(8rem, 0.9fr) minmax(12rem, 1.8fr) auto auto;
  gap: 0.5rem;
  align-items: end;
  padding: 0.5rem;
  border: 1px solid var(--lariv-color-2);
  border-radius: 0.25rem;
  background: var(--lariv-color-0);
  color: var(--lariv-color-0-text);
}
@media (max-width: 900px) {
  .row {
    grid-template-columns: 1fr;
  }
}
.field {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  min-width: 0;
  flex: 1 1 12rem;
}
.field > span {
  font-size: 0.75rem;
  font-weight: 700;
  color: inherit;
}
.field input[type="text"] {
  width: 100%;
  box-sizing: border-box;
  height: 2.25rem;
  padding-inline: 0.625rem;
  border-radius: 0.25rem;
  border: 1px solid var(--lariv-color-3);
  background: var(--lariv-color-0);
  color: var(--lariv-color-0-text);
  font: inherit;
  font-size: 0.875rem;
}
.field input[type="text"].mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
}
.field input[type="text"]:focus-visible {
  outline: 2px solid var(--lariv-selection-6);
  outline-offset: 1px;
  border-color: var(--lariv-selection-6);
}
.check-field {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  height: 2.25rem;
  font-size: 0.8125rem;
  font-weight: 600;
  cursor: pointer;
  white-space: nowrap;
}
.check-field input[type="checkbox"] {
  width: 1rem;
  height: 1rem;
  margin: 0;
  cursor: pointer;
}
.actions {
  display: inline-flex;
  gap: 0.25rem;
  align-items: center;
}
button.btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 2.25rem;
  min-width: 2.25rem;
  padding-inline: 0.625rem;
  border-radius: 0.25rem;
  border: 1px solid var(--lariv-color-3);
  background: var(--lariv-color-0);
  color: var(--lariv-color-0-text);
  font: inherit;
  font-size: 0.8125rem;
  font-weight: 600;
  cursor: pointer;
}
button.btn:hover:not(:disabled) {
  background: var(--lariv-color-2);
  color: var(--lariv-color-2-text);
}
button.btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
button.btn-danger {
  border-color: var(--lariv-danger-3);
  background: var(--lariv-danger-0);
  color: var(--lariv-danger-0-text);
}
button.btn-danger:hover:not(:disabled) {
  background: var(--lariv-danger-2);
  color: var(--lariv-danger-2-text);
}
button.btn-add {
  align-self: flex-start;
  margin-top: 0.25rem;
}
.empty {
  font-size: 0.875rem;
  font-style: italic;
  padding: 0.5rem 0;
}
</style>
<span part="label"></span>
<div part="sections"></div>
<button part="add-section" type="button" class="btn btn-add">+ Add section</button>`;

    const labelEl = this.shadowRoot.querySelector('[part="label"]');
    labelEl.textContent = this.getAttribute("label") || "Salary structure";
    this.#root = this.shadowRoot.querySelector('[part="sections"]');

    this.shadowRoot.querySelector('[part="add-section"]').addEventListener("click", () => {
      this.#sections.push({
        section_name: "",
        rows: [{ name: "", variable_name: "", expression: "", currency: true }],
      });
      this.#render();
      this.#sync();
    });

    this.#sections = this.#parseInitial(this.getAttribute("value"));
    this.#render();
    this.#sync();
  }

  get value() {
    return JSON.stringify(this.#sections);
  }

  #parseInitial(raw) {
    try {
      const parsed = JSON.parse(raw || "[]");
      if (!Array.isArray(parsed)) return [];
      return parsed.map((sec) => ({
        section_name: typeof sec?.section_name === "string" ? sec.section_name : "",
        rows: Array.isArray(sec?.rows)
          ? sec.rows.map((r) => ({
              name: typeof r?.name === "string" ? r.name : "",
              variable_name: typeof r?.variable_name === "string" ? r.variable_name : "",
              expression: typeof r?.expression === "string" ? r.expression : "",
              currency: Boolean(r?.currency),
            }))
          : [],
      }));
    } catch {
      return [];
    }
  }

  #move(arr, from, to) {
    if (to < 0 || to >= arr.length) return;
    const [item] = arr.splice(from, 1);
    arr.splice(to, 0, item);
  }

  #makeTextField(label, value, placeholder, isMono, onInput) {
    const wrap = document.createElement("label");
    wrap.className = "field";
    const span = document.createElement("span");
    span.textContent = label;
    const input = document.createElement("input");
    input.type = "text";
    input.value = value;
    input.placeholder = placeholder;
    if (isMono) input.className = "mono";
    input.addEventListener("input", () => {
      onInput(input.value);
      this.#sync();
    });
    wrap.append(span, input);
    return wrap;
  }

  #makeBtn(text, ariaLabel, className, disabled, onClick) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = className;
    btn.textContent = text;
    btn.setAttribute("aria-label", ariaLabel);
    btn.disabled = Boolean(disabled);
    btn.addEventListener("click", onClick);
    return btn;
  }

  #render() {
    this.#root.replaceChildren();
    if (this.#sections.length === 0) {
      const empty = document.createElement("div");
      empty.className = "empty";
      empty.textContent = "No sections configured. Click \"+ Add section\" to start.";
      this.#root.append(empty);
      return;
    }

    this.#sections.forEach((sec, si) => {
      const secEl = document.createElement("div");
      secEl.className = "section";

      const header = document.createElement("div");
      header.className = "section-header";
      const secNameField = this.#makeTextField(
        `Section ${si + 1} name`,
        sec.section_name,
        "e.g. A. Gross Salary",
        false,
        (val) => {
          this.#sections[si].section_name = val;
        }
      );

      const secActions = document.createElement("div");
      secActions.className = "actions";
      secActions.append(
        this.#makeBtn("↑", "Move section up", "btn", si === 0, () => {
          this.#move(this.#sections, si, si - 1);
          this.#render();
          this.#sync();
        }),
        this.#makeBtn("↓", "Move section down", "btn", si === this.#sections.length - 1, () => {
          this.#move(this.#sections, si, si + 1);
          this.#render();
          this.#sync();
        }),
        this.#makeBtn("Remove", "Remove section", "btn btn-danger", false, () => {
          this.#sections.splice(si, 1);
          this.#render();
          this.#sync();
        })
      );
      header.append(secNameField, secActions);

      const rowsEl = document.createElement("div");
      rowsEl.className = "rows";

      sec.rows.forEach((row, ri) => {
        const rowEl = document.createElement("div");
        rowEl.className = "row";

        const nameField = this.#makeTextField("Name", row.name, "e.g. Allowances", false, (val) => {
          this.#sections[si].rows[ri].name = val;
        });
        const varField = this.#makeTextField("Variable", row.variable_name, "e.g. allowances", true, (val) => {
          this.#sections[si].rows[ri].variable_name = val;
        });
        const exprField = this.#makeTextField("Expression", row.expression, "e.g. round(basic_salary * 0.8)", true, (val) => {
          this.#sections[si].rows[ri].expression = val;
        });

        const curLabel = document.createElement("label");
        curLabel.className = "check-field";
        const curInput = document.createElement("input");
        curInput.type = "checkbox";
        curInput.checked = Boolean(row.currency);
        curInput.addEventListener("change", () => {
          this.#sections[si].rows[ri].currency = curInput.checked;
          this.#sync();
        });
        const curText = document.createElement("span");
        curText.textContent = "Currency";
        curLabel.append(curInput, curText);

        const rowActions = document.createElement("div");
        rowActions.className = "actions";
        rowActions.append(
          this.#makeBtn("↑", "Move row up", "btn", ri === 0, () => {
            this.#move(this.#sections[si].rows, ri, ri - 1);
            this.#render();
            this.#sync();
          }),
          this.#makeBtn("↓", "Move row down", "btn", ri === sec.rows.length - 1, () => {
            this.#move(this.#sections[si].rows, ri, ri + 1);
            this.#render();
            this.#sync();
          }),
          this.#makeBtn("×", "Remove row", "btn btn-danger", false, () => {
            this.#sections[si].rows.splice(ri, 1);
            this.#render();
            this.#sync();
          })
        );

        rowEl.append(nameField, varField, exprField, curLabel, rowActions);
        rowsEl.append(rowEl);
      });

      const addRowBtn = this.#makeBtn("+ Add row", "Add row", "btn btn-add", false, () => {
        this.#sections[si].rows.push({ name: "", variable_name: "", expression: "", currency: true });
        this.#render();
        this.#sync();
      });

      secEl.append(header, rowsEl, addRowBtn);
      this.#root.append(secEl);
    });
  }

  #sync() {
    const val = this.value;
    this.internals_.setFormValue(val);
    this.setAttribute("value", val);
    this.dispatchEvent(new Event("change", { bubbles: true }));
  }
}

if (!customElements.get("lariv-input-salary-structure")) {
  customElements.define("lariv-input-salary-structure", LarivInputSalaryStructure);
}
