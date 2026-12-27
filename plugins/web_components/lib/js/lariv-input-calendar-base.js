import { Calendar } from "./lariv-calendarjs.js";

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

function pad2(n) {
  return String(n).padStart(2, "0");
}

const calendarIcon = (color) =>
  `url("data:image/svg+xml,${encodeURIComponent(
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="${color}" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="18" rx="2"/><line x1="16" y1="2" x2="16" y2="6"/><line x1="8" y1="2" x2="8" y2="6"/><line x1="3" y1="10" x2="21" y2="10"/></svg>`
  )}")`;

const clockIcon = (color) =>
  `url("data:image/svg+xml,${encodeURIComponent(
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="${color}" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><polyline points="12 7 12 12 15 15"/></svg>`
  )}")`;

function calendarjsStyleURL() {
  const node = document.querySelector("script[data-lariv-routes]");
  if (!node) return "/web-components/calendarjs/style.css";
  try {
    const routes = JSON.parse(node.textContent || "{}");
    const tmpl = routes.calendarjs || "/web-components/calendarjs/{name}";
    const url = tmpl.replace("{name}", "style.css");
    return routes.calendarjsVersion ? `${url}?v=${encodeURIComponent(routes.calendarjsVersion)}` : url;
  } catch {
    return "/web-components/calendarjs/style.css";
  }
}

export function normalizeCalendarInputValue(mode, raw) {
  const s = String(raw ?? "").trim();
  if (!s) return "";
  if (mode === "time") {
    const m = s.match(/^(\d{1,2}):(\d{2})(?::\d{2})?$/);
    if (!m) return s;
    const h = Math.min(23, Math.max(0, Number(m[1])));
    const min = Math.min(59, Math.max(0, Number(m[2])));
    return `${pad2(h)}:${pad2(min)}`;
  }
  if (mode === "datetime") {
    const m = s.match(/^(\d{4}-\d{2}-\d{2})[T\s](\d{1,2}):(\d{2})(?::\d{2})?/);
    if (m) {
      const h = Math.min(23, Math.max(0, Number(m[2])));
      const min = Math.min(59, Math.max(0, Number(m[3])));
      return `${m[1]}T${pad2(h)}:${pad2(min)}`;
    }
    const d = s.match(/^(\d{4}-\d{2}-\d{2})$/);
    if (d) return `${d[1]}T00:00`;
    return s;
  }
  if (mode === "month") {
    const m = s.match(/^(\d{4})-(\d{1,2})/);
    if (!m) return s;
    const month = Math.min(12, Math.max(1, Number(m[2])));
    return `${m[1]}-${pad2(month)}`;
  }
  // date
  const d = s.match(/^(\d{4}-\d{2}-\d{2})/);
  return d ? d[1] : s;
}

export function displayCalendarInputValue(mode, normalized) {
  if (!normalized) return "";
  if (mode === "datetime") {
    return normalized.replace("T", " ");
  }
  return normalized;
}

function defaultPlaceholder(mode) {
  if (mode === "time") return "HH:MM";
  if (mode === "datetime") return "YYYY-MM-DD HH:MM";
  if (mode === "month") return "YYYY-MM";
  return "YYYY-MM-DD";
}

function calendarSeedValue(mode, normalized) {
  if (mode === "time") {
    const now = new Date();
    const today = `${now.getFullYear()}-${pad2(now.getMonth() + 1)}-${pad2(now.getDate())}`;
    const time = /^\d{2}:\d{2}$/.test(normalized) ? normalized : "09:00";
    return `${today} ${time}:00`;
  }
  if (mode === "datetime") {
    if (/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(normalized)) {
      return `${normalized.replace("T", " ")}:00`;
    }
    const now = new Date();
    return `${now.getFullYear()}-${pad2(now.getMonth() + 1)}-${pad2(now.getDate())} ${pad2(now.getHours())}:${pad2(now.getMinutes())}:00`;
  }
  if (mode === "month") {
    if (/^\d{4}-\d{2}$/.test(normalized)) return `${normalized}-01`;
    const now = new Date();
    return `${now.getFullYear()}-${pad2(now.getMonth() + 1)}-01`;
  }
  if (/^\d{4}-\d{2}-\d{2}$/.test(normalized)) return normalized;
  const now = new Date();
  return `${now.getFullYear()}-${pad2(now.getMonth() + 1)}-${pad2(now.getDate())}`;
}

const STYLES = `
:host {
  display: block;
  position: relative;
  margin-block: 0.25rem;
  color: var(--lariv-base-content, #18181b);
  font: inherit;
  font-family: Satoshi, sans-serif;
}
:host([hidden]) { display: none; }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }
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
:host-context([data-theme="dark"]) label[part="label"] {
  color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent);
}
[part="control"] {
  width: 100%;
  box-sizing: border-box;
  padding: 0 2.25rem 0 0.75rem;
  border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent);
  border-radius: 0.25rem;
  background-color: var(--lariv-base-100, #fff);
  background-image: ${calendarIcon("#52525b")};
  background-repeat: no-repeat;
  background-position: right 0.65rem center;
  background-size: 1rem;
  color: var(--lariv-base-content, #18181b);
  font: inherit;
  font-size: 0.875rem;
  font-weight: 600;
  height: 2.5rem;
  cursor: pointer;
  box-shadow: 0 1px 0 color-mix(in srgb, var(--lariv-base-content, #18181b) 2%, transparent) inset, 0 -1px 0 rgb(255 255 255 / 0.1) inset;
}
[part="control"].is-time {
  background-image: ${clockIcon("#52525b")};
}
:host-context([data-theme="dark"]) [part="control"] {
  border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent);
  background-color: var(--lariv-base-100, #1d232a);
  background-image: ${calendarIcon("#a6adbb")};
  color: var(--lariv-base-content, #e4e7ec);
}
:host-context([data-theme="dark"]) [part="control"].is-time {
  background-image: ${clockIcon("#a6adbb")};
}
[part="control"]::placeholder {
  color: color-mix(in srgb, var(--lariv-base-content, #18181b) 40%, transparent);
  font-weight: 500;
}
:host-context([data-theme="dark"]) [part="control"]::placeholder {
  color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 45%, transparent);
}
[part="control"]:focus {
  outline: 2px solid var(--lariv-primary, #422ad5);
  outline-offset: 2px;
}
:host-context([data-theme="dark"]) [part="control"]:focus {
  outline-color: var(--lariv-primary, #661ae6);
}
[part="popover"] {
  position: fixed;
  z-index: 1000;
  width: 296px;
  border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 16%, transparent);
  border-radius: 0.75rem;
  background: var(--lariv-base-100, #fff);
  box-shadow: 0 12px 32px rgb(0 0 0 / 0.14), 0 2px 6px rgb(0 0 0 / 0.06);
  overflow: hidden;
  padding: 0.5rem;
  box-sizing: border-box;
}
[part="popover"][hidden] { display: none; }
:host-context([data-theme="dark"]) [part="popover"] {
  border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 18%, transparent);
  background: var(--lariv-base-100, #1d232a);
  box-shadow: 0 14px 36px rgb(0 0 0 / 0.48);
}
:host([data-mode="time"]) [part="popover"] {
  width: 224px;
}
:host .lm-calendar {
  font-family: Satoshi, sans-serif;
  background: transparent;
  color: var(--lariv-base-content, #18181b);
  --lm-border-color: color-mix(in srgb, var(--lariv-base-content, #18181b) 14%, transparent);
  --lm-border-color-light: color-mix(in srgb, var(--lariv-base-content, #18181b) 12%, transparent);
  --lm-font-color: var(--lariv-base-content, #18181b);
  --lm-background-color-highlight: color-mix(in srgb, var(--lariv-base-content, #18181b) 8%, transparent);
  --lm-background-color-active: color-mix(in srgb, var(--lariv-base-content, #18181b) 14%, transparent);
  --lm-main-color: var(--lariv-primary, #422ad5);
}
:host .lm-calendar.lm-dark-mode {
  color: var(--lariv-base-content, #e4e7ec);
  --lm-border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 18%, transparent);
  --lm-border-color-light: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 14%, transparent);
  --lm-font-color: var(--lariv-base-content, #e4e7ec);
  --lm-background-color-highlight: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 12%, transparent);
  --lm-background-color-active: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 18%, transparent);
  --lm-main-color: var(--lariv-primary, #661ae6);
}
:host .lm-calendar-header > div:first-child {
  padding: 0.25rem 0.25rem 0.5rem;
  gap: 0.5rem;
}
:host .lm-calendar-header .lm-calendar-labels {
  margin: 0;
  padding: 0;
  gap: 0.125rem;
}
:host .lm-calendar-header .lm-calendar-labels > button {
  font-family: inherit;
  font-size: 0.95rem;
  font-weight: 700;
  padding: 0.25rem 0.45rem;
  border-radius: 0.375rem;
  color: inherit;
  background: transparent;
  border: 0;
  transition: background-color 120ms ease;
}
:host .lm-calendar-header .lm-calendar-labels > button:hover {
  background: var(--lm-background-color-highlight);
}
:host .lm-calendar-navigation {
  gap: 0.25rem;
}
:host .lm-calendar .lm-calendar-icon {
  font-family: inherit;
  font-size: 1.1rem;
  font-weight: 600;
  width: 1.85rem;
  height: 1.85rem;
  line-height: 1;
  border-radius: 0.375rem;
  border: 1px solid var(--lm-border-color);
  background: transparent;
  color: inherit;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  transition: background-color 120ms ease;
}
:host .lm-calendar .lm-calendar-icon:hover {
  background: var(--lm-background-color-highlight);
}
:host .lm-calendar-weekdays {
  padding: 0 0.15rem;
  font-size: 0.72rem;
  text-transform: uppercase;
  letter-spacing: 0.04em;
  opacity: 0.6;
}
:host .lm-calendar-weekdays > div {
  padding: 0.25rem 0;
  line-height: 1.4;
  font-weight: 700;
}
:host .lm-calendar-content {
  padding: 0.2rem 0.15rem 0.35rem;
  gap: 0.15rem;
  font-size: 0.82rem;
}
:host .lm-calendar-content > div {
  aspect-ratio: 1 / 1;
  min-width: 0;
  padding: 0;
  border-radius: 0.45rem;
  font-weight: 500;
  color: inherit;
  transition: background-color 100ms ease, color 100ms ease;
}
:host .lm-calendar-content > div:hover {
  background-color: var(--lm-background-color-highlight);
  color: inherit;
}
:host .lm-calendar-content > div[data-grey="true"] {
  color: color-mix(in srgb, currentColor 32%, transparent);
}
:host .lm-calendar-content > div[data-bold="true"] {
  font-weight: 700;
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--lm-main-color) 45%, transparent);
}
:host .lm-calendar-content > div[data-selected="true"] {
  background-color: var(--lm-main-color);
  color: #ffffff;
  font-weight: 700;
  box-shadow: none;
}
:host .lm-calendar-content > div[data-selected="true"]:hover {
  background-color: var(--lm-main-color);
  color: #ffffff;
  filter: brightness(1.06);
}
:host .lm-calendar-content:focus > div[data-selected="true"] {
  outline: 2px solid color-mix(in srgb, var(--lm-main-color) 45%, transparent);
  outline-offset: 1px;
}
:host .lm-calendar-footer {
  margin: 0.25rem 0 0;
  padding: 0.5rem 0.2rem 0.1rem;
  border-top: 1px solid var(--lm-border-color);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  line-height: normal;
}
:host .lm-calendar-footer > div {
  flex: none;
}
:host([data-mode="date"]) .lm-calendar-footer,
:host([data-mode="month"]) .lm-calendar-footer {
  display: none;
}
:host([data-mode="month"]) .lm-calendar-weekdays,
:host([data-mode="month"]) .lm-calendar-labels > button[data-view="months"] {
  display: none;
}
:host([data-mode="month"]) .lm-calendar-content {
  grid-template-columns: repeat(4, 1fr);
  gap: 0.3rem;
  padding: 0.35rem 0.2rem 0.25rem;
}
:host([data-mode="month"]) .lm-calendar-content > div {
  aspect-ratio: auto;
  min-height: 2.5rem;
  font-weight: 600;
}
:host([data-mode="time"]) .lm-calendar-header,
:host([data-mode="time"]) .lm-calendar-content {
  display: none;
}
:host([data-mode="time"]) .lm-calendar-footer {
  border-top: 0;
  margin-top: 0;
  padding: 0.25rem;
}
:host .lm-calendar-time {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  font-weight: 700;
}
:host .lm-calendar-time[data-visible="false"] {
  display: none;
}
:host .lm-calendar-footer .lm-calendar-control {
  appearance: none;
  -webkit-appearance: none;
  -moz-appearance: none;
  border: 1px solid var(--lm-border-color);
  border-radius: 0.375rem;
  background: var(--lm-background-color-highlight);
  color: inherit;
  font: inherit;
  font-size: 0.875rem;
  font-weight: 700;
  padding: 0.35rem 0.5rem;
  margin: 0;
  min-width: 3rem;
  text-align: center;
  cursor: pointer;
}
:host .lm-calendar-footer select:focus {
  background: var(--lm-background-color-active);
  outline: 2px solid var(--lm-main-color);
  outline-offset: 1px;
}
:host .lm-calendar-footer .lm-calendar-update {
  flex: 1;
  display: flex;
  justify-content: flex-end;
}
:host .lm-calendar-footer input[type="button"] {
  width: auto;
  min-width: 4.5rem;
  border: 0;
  border-radius: 0.375rem;
  background: var(--lm-main-color);
  color: #ffffff;
  font: inherit;
  font-size: 0.8125rem;
  font-weight: 700;
  padding: 0.42rem 0.85rem;
  cursor: pointer;
  transition: filter 120ms ease;
}
:host .lm-calendar-footer input[type="button"]:hover {
  filter: brightness(1.08);
}
[part="popover-footer"] {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  margin-top: 0.35rem;
  padding: 0.45rem 0.2rem 0.1rem;
  border-top: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 12%, transparent);
}
:host-context([data-theme="dark"]) [part="popover-footer"] {
  border-top-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 14%, transparent);
}
[part="popover-footer"]:empty { display: none; }
[part="footer-btn"] {
  border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 16%, transparent);
  border-radius: 0.375rem;
  background: transparent;
  color: inherit;
  font: inherit;
  font-size: 0.75rem;
  font-weight: 700;
  padding: 0.28rem 0.65rem;
  cursor: pointer;
  transition: background-color 120ms ease;
}
:host-context([data-theme="dark"]) [part="footer-btn"] {
  border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 18%, transparent);
}
[part="footer-btn"]:hover {
  background: color-mix(in srgb, var(--lariv-base-content, #18181b) 8%, transparent);
}
:host-context([data-theme="dark"]) [part="footer-btn"]:hover {
  background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 12%, transparent);
}
`;

export class LarivInputCalendarBase extends HTMLElement {
  static formAssociated = true;
  static mode = "date"; // date | datetime | time | month

  #control = null;
  #popover = null;
  #mount = null;
  #value = "";
  #instance = null;
  #themeObserver = null;
  #open = false;

  #onDocPointerDown = (e) => {
    if (!this.#open) return;
    if (e.composedPath().includes(this)) return;
    this.#close();
  };

  #onDocKeyDown = (e) => {
    if (!this.#open) return;
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      this.#close();
    }
  };

  #onReposition = () => {
    if (this.#open) this.#positionPopover();
  };

  constructor() {
    super();
    this.internals_ = this.attachInternals();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    const mode = this.constructor.mode || "date";
    this.dataset.mode = mode;

    if (this.shadowRoot.childElementCount === 0) {
      const link = document.createElement("link");
      link.rel = "stylesheet";
      link.href = calendarjsStyleURL();
      this.shadowRoot.appendChild(link);

      const style = document.createElement("style");
      style.textContent = STYLES;
      this.shadowRoot.appendChild(style);

      const label = document.createElement("label");
      label.setAttribute("part", "label");
      label.textContent = this.getAttribute("label") || "";
      this.shadowRoot.appendChild(label);

      const input = document.createElement("input");
      input.setAttribute("part", "control");
      if (mode === "time") input.classList.add("is-time");
      input.type = "text";
      input.autocomplete = "off";
      const labelText = this.getAttribute("label") || "";
      input.placeholder = this.getAttribute("placeholder") || defaultPlaceholder(mode);
      for (const a of ["name", "min", "max", "aria-label", "aria-describedby", "aria-invalid"]) {
        if (this.hasAttribute(a)) input.setAttribute(a, this.getAttribute(a));
      }
      if (this.hasAttribute("required")) input.required = true;
      if (this.hasAttribute("disabled")) input.disabled = true;
      if (this.hasAttribute("readonly")) input.readOnly = true;
      if (labelText && !input.hasAttribute("aria-label")) input.setAttribute("aria-label", labelText);
      this.shadowRoot.appendChild(input);
      this.#control = input;

      const popover = document.createElement("div");
      popover.setAttribute("part", "popover");
      popover.hidden = true;

      const mount = document.createElement("div");
      mount.setAttribute("part", "mount");
      popover.appendChild(mount);

      const footer = document.createElement("div");
      footer.setAttribute("part", "popover-footer");
      if (mode !== "time") {
        const todayBtn = document.createElement("button");
        todayBtn.type = "button";
        todayBtn.setAttribute("part", "footer-btn");
        todayBtn.textContent = mode === "datetime" ? "Now" : mode === "month" ? "This month" : "Today";
        todayBtn.addEventListener("click", () => {
          const now = new Date();
          const dateStr = `${now.getFullYear()}-${pad2(now.getMonth() + 1)}-${pad2(now.getDate())}`;
          const val = mode === "datetime"
            ? `${dateStr}T${pad2(now.getHours())}:${pad2(now.getMinutes())}`
            : mode === "month"
              ? `${now.getFullYear()}-${pad2(now.getMonth() + 1)}`
              : dateStr;
          this.#setValueInternal(val, true);
          this.#close();
        });
        footer.appendChild(todayBtn);
      }
      if (!this.hasAttribute("required")) {
        const clearBtn = document.createElement("button");
        clearBtn.type = "button";
        clearBtn.setAttribute("part", "footer-btn");
        clearBtn.textContent = "Clear";
        clearBtn.addEventListener("click", () => {
          this.#setValueInternal("", true);
          this.#close();
        });
        footer.appendChild(clearBtn);
      }
      if (footer.childElementCount > 0) {
        popover.appendChild(footer);
      }

      this.shadowRoot.appendChild(popover);
      this.#popover = popover;
      this.#mount = mount;

      if (mode === "month") {
        mount.addEventListener("click", (e) => {
          if (!this.#open || !this.#instance) return;
          const cell = e.target.closest?.(".lm-calendar-content > div");
          if (!cell || !cell.parentElement) return;
          const view = this.#instance.view;
          if (view === "months") {
            const idx = Array.prototype.indexOf.call(cell.parentElement.children, cell);
            if (idx < 0 || idx > 11) return;
            const yr = Number(this.#instance.year);
            if (!Number.isFinite(yr) || yr < 1000) return;
            e.preventDefault();
            e.stopPropagation();
            this.#setValueInternal(`${yr}-${pad2(idx + 1)}`, true);
            this.#close();
          } else if (view === "years") {
            queueMicrotask(() => {
              if (this.#open && this.#instance) {
                this.#instance.setView("months");
              }
            });
          }
        }, true);
      }

      const initial = normalizeCalendarInputValue(mode, this.getAttribute("value") || "");
      this.#value = initial;
      input.value = displayCalendarInputValue(mode, initial);
      this.internals_.setFormValue(this.#value);

      label.addEventListener("click", () => {
        input.focus();
        this.#openPopover();
      });
      input.addEventListener("click", () => this.#openPopover());
      input.addEventListener("keydown", (e) => {
        if (e.key === "ArrowDown" || (e.key === "Enter" && !this.#open)) {
          e.preventDefault();
          this.#openPopover();
        }
      });
      input.addEventListener("input", () => {
        const norm = normalizeCalendarInputValue(mode, input.value);
        this.#value = norm;
        this.internals_.setFormValue(norm);
        this.setAttribute("value", norm);
      });
      input.addEventListener("change", () => {
        const norm = normalizeCalendarInputValue(mode, input.value);
        this.#setValueInternal(norm, true);
      });
    }

    document.addEventListener("pointerdown", this.#onDocPointerDown, true);
    document.addEventListener("keydown", this.#onDocKeyDown, true);
    window.addEventListener("resize", this.#onReposition);
    window.addEventListener("scroll", this.#onReposition, true);

    this.#themeObserver = new MutationObserver(() => this.#syncTheme());
    this.#themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
  }

  disconnectedCallback() {
    document.removeEventListener("pointerdown", this.#onDocPointerDown, true);
    document.removeEventListener("keydown", this.#onDocKeyDown, true);
    window.removeEventListener("resize", this.#onReposition);
    window.removeEventListener("scroll", this.#onReposition, true);
    this.#themeObserver?.disconnect();
    this.#themeObserver = null;
    this.#close();
  }

  #syncTheme() {
    const root = this.#mount?.querySelector(".lm-calendar");
    if (!root) return;
    root.classList.toggle("lm-dark-mode", document.documentElement.getAttribute("data-theme") === "dark");
  }

  #openPopover() {
    if (!this.#popover || !this.#control) return;
    if (this.#control.disabled || this.#control.readOnly) return;
    if (this.#open) {
      this.#positionPopover();
      return;
    }

    const mode = this.constructor.mode || "date";
    this.#mount.innerHTML = "";

    const opts = {
      type: "inline",
      footer: true,
      time: mode === "datetime" || mode === "time",
      wheel: false,
      value: calendarSeedValue(mode, this.#value),
      onchange: (self, val) => {
        if (mode === "month") return;
        const next = this.#extractFromCalendar(mode, self, val);
        this.#setValueInternal(next, true);
        if (mode === "date") this.#close();
      },
    };
    this.#instance = Calendar(this.#mount, opts);
    if (mode === "month") {
      this.#instance.setView("months");
    }
    this.#syncTheme();

    const navBtns = this.#mount.querySelectorAll(".lm-calendar-navigation button");
    if (navBtns.length >= 2) {
      navBtns[0].textContent = "‹";
      navBtns[0].setAttribute("aria-label", mode === "month" ? "Previous year" : "Previous month");
      navBtns[1].textContent = "›";
      navBtns[1].setAttribute("aria-label", mode === "month" ? "Next year" : "Next month");
    }

    const updateBtn = this.#mount.querySelector('.lm-calendar-update input[type="button"]');
    if (updateBtn) {
      updateBtn.addEventListener("click", () => {
        const next = this.#extractFromCalendar(mode, this.#instance, this.#instance?.getValue?.());
        this.#setValueInternal(next, true);
        this.#close();
      });
    }

    this.#popover.hidden = false;
    this.#open = true;
    this.#positionPopover();
  }

  #extractFromCalendar(mode, inst, rawVal) {
    const datePart = (() => {
      if (typeof rawVal === "string" && /^\d{4}-\d{2}-\d{2}/.test(rawVal)) {
        return rawVal.slice(0, 10);
      }
      if (/^\d{4}-\d{2}-\d{2}/.test(this.#value)) {
        return this.#value.slice(0, 10);
      }
      const now = new Date();
      return `${now.getFullYear()}-${pad2(now.getMonth() + 1)}-${pad2(now.getDate())}`;
    })();

    if (mode === "date") {
      return datePart;
    }

    const timeSelects = this.#mount?.querySelectorAll(".lm-calendar-time select");
    let hh = inst?.hour ?? 0;
    let mm = inst?.minute ?? 0;
    if (timeSelects && timeSelects.length >= 2) {
      hh = Number(timeSelects[0].value);
      mm = Number(timeSelects[1].value);
    } else if (typeof rawVal === "string") {
      const m = rawVal.match(/[T\s](\d{1,2}):(\d{2})/);
      if (m) {
        hh = Number(m[1]);
        mm = Number(m[2]);
      }
    }
    const timeStr = `${pad2(Number.isFinite(hh) ? hh : 0)}:${pad2(Number.isFinite(mm) ? mm : 0)}`;
    if (mode === "time") {
      return timeStr;
    }
    return `${datePart}T${timeStr}`;
  }

  #positionPopover() {
    if (!this.#popover || !this.#control) return;
    const rect = this.#control.getBoundingClientRect();
    const popRect = this.#popover.getBoundingClientRect();
    const margin = 6;
    const vw = window.innerWidth;
    const vh = window.innerHeight;

    let top = rect.bottom + margin;
    if (top + popRect.height > vh - margin && rect.top - popRect.height - margin > margin) {
      top = rect.top - popRect.height - margin;
    }
    let left = rect.left;
    if (left + popRect.width > vw - margin) {
      left = Math.max(margin, vw - popRect.width - margin);
    }
    this.#popover.style.top = `${Math.max(margin, top)}px`;
    this.#popover.style.left = `${Math.max(margin, left)}px`;
  }

  #close() {
    if (this.#popover) this.#popover.hidden = true;
    this.#open = false;
    this.#instance = null;
  }

  #setValueInternal(raw, emit) {
    const mode = this.constructor.mode || "date";
    const norm = normalizeCalendarInputValue(mode, raw);
    const changed = norm !== this.#value;
    this.#value = norm;
    this.setAttribute("value", norm);
    if (this.#control) {
      this.#control.value = displayCalendarInputValue(mode, norm);
    }
    this.internals_?.setFormValue(norm);
    if (emit && changed) {
      this.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
      this.dispatchEvent(new Event("change", { bubbles: true, composed: true }));
    }
  }

  get value() {
    return this.#value;
  }

  set value(v) {
    this.#setValueInternal(v, false);
  }
}
