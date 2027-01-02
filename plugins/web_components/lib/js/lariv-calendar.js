import { Calendar, Helpers } from "./lariv-calendarjs.js";
import { fetchFragment, navigateTo } from "./lariv-runtime.js";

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

function parseYearMonth(raw) {
  if (typeof raw === "string" && /^\d{4}-\d{2}$/.test(raw.trim())) {
    const [y, m] = raw.trim().split("-").map(Number);
    if (m >= 1 && m <= 12) return { year: y, month: m };
  }
  const now = new Date();
  return { year: now.getFullYear(), month: now.getMonth() + 1 };
}

function localTodayKey() {
  const now = new Date();
  return `${now.getFullYear()}-${pad2(now.getMonth() + 1)}-${pad2(now.getDate())}`;
}

function parseJSONAttr(raw, fallback) {
  if (!raw) return fallback;
  try {
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed : fallback;
  } catch {
    return fallback;
  }
}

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

function handleInternalNav(e, href) {
  if (!href) return;
  if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  if (!href.startsWith("/") || href.startsWith("//")) return;
  e.preventDefault();
  navigateTo(href);
}

const SHADOW_OVERRIDES = `
:host {
  display: flex;
  flex-direction: column;
  gap: 0.9rem;
  font-family: Satoshi, sans-serif;
  color: var(--lariv-color-0-text);
}
:host([hidden]) { display: none; }
[part="mount"] {
  overflow-x: auto;
}
:host .lm-calendar {
  font-family: Satoshi, sans-serif;
  width: 100%;
  min-width: 700px;
  background: var(--lariv-color-0);
  color: var(--lariv-color-0-text);
  --lm-border-color: var(--lariv-color-2);
  --lm-border-color-light: var(--lariv-color-1);
  --lm-font-color: var(--lariv-color-0-text);
  --lm-background-color-highlight: var(--lariv-color-1);
  --lm-background-color-active: var(--lariv-color-2);
  --lm-main-color: var(--lariv-selection-4);
}
:host .lm-calendar.lm-dark-mode {
  background: var(--lariv-color-0);
  color: var(--lariv-color-0-text);
  --lm-border-color: var(--lariv-color-3);
  --lm-border-color-light: var(--lariv-color-2);
  --lm-font-color: var(--lariv-color-0-text);
  --lm-background-color-highlight: var(--lariv-color-2);
  --lm-background-color-active: var(--lariv-color-3);
  --lm-main-color: var(--lariv-selection-4);
}
:host .lm-calendar-container {
  border: 1px solid var(--lm-border-color);
  border-radius: 0.75rem;
  overflow: hidden;
  background: var(--lariv-color-0);
}
:host .lm-calendar.lm-dark-mode .lm-calendar-container {
  background: var(--lariv-color-0);
}
:host .lm-calendar-header > div:first-child {
  padding: 0.65rem 0.85rem;
  border-bottom: 1px solid var(--lm-border-color);
}
:host .lm-calendar-header .lm-calendar-labels {
  margin: 0;
  padding: 0;
  gap: 0.2rem;
}
:host .lm-calendar-header .lm-calendar-labels > button {
  font-family: inherit;
  font-size: 1.05rem;
  font-weight: 700;
  padding: 0.25rem 0.5rem;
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
  gap: 0.375rem;
}
:host .lm-calendar .lm-calendar-icon {
  font-family: inherit;
  font-size: 1.15rem;
  font-weight: 600;
  width: 2rem;
  height: 2rem;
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
:host .lm-calendar[data-grid="true"] .lm-calendar-weekdays {
  background: var(--lm-background-color-highlight);
  font-size: 0.72rem;
  text-transform: uppercase;
  letter-spacing: 0.04em;
  color: color-mix(in oklab, var(--lm-font-color) 65%, transparent);
}
:host .lm-calendar[data-grid="true"] .lm-calendar-weekdays > div {
  padding: 0.45rem 0.5rem;
  line-height: 1.4;
  border-right: 1px solid var(--lm-border-color);
}
:host .lm-calendar[data-grid="true"] .lm-calendar-weekdays > div:last-child {
  border-right: 0;
}
:host .lm-calendar[data-grid="true"] .lm-calendar-content {
  border: 0;
  padding: 0;
}
:host .lm-calendar[data-grid="true"] .lm-calendar-content > div {
  aspect-ratio: auto;
  min-height: 5.5rem;
  padding: 0.45rem 0.5rem;
  border-top: 1px solid var(--lm-border-color);
  border-left: 1px solid var(--lm-border-color);
  border-right: 0;
  border-bottom: 0;
  border-radius: 0;
  justify-content: flex-start;
  align-items: stretch;
  text-align: left;
  gap: 0.25rem;
  position: relative;
  box-sizing: border-box;
  background-color: transparent;
  color: inherit;
}
:host .lm-calendar[data-grid="true"] .lm-calendar-content > div:nth-child(7n + 1) {
  border-left: 0;
}
:host .lm-calendar[data-grid="true"] .lm-calendar-content > div:hover {
  background-color: var(--lm-background-color-highlight);
  color: inherit;
}
:host .lm-calendar-content > div[data-grey="true"] {
  color: color-mix(in oklab, currentColor 32%, transparent);
  background-color: color-mix(in oklab, currentColor 2.5%, transparent);
}
:host .lm-calendar-content > div[data-event="true"]::before {
  display: none;
}
:host .lm-calendar-content > div[data-selected="true"] {
  background-color: transparent;
  color: inherit;
  font-weight: inherit;
}
:host .lm-calendar-content > div.status-weekend,
:host .lm-calendar-content > div.status-pre_joining {
  background-color: color-mix(in oklab, currentColor 4%, transparent);
}
:host .lm-calendar-content > div.status-present {
  background-color: var(--lariv-success-0);
  color: var(--lariv-success-0-text);
}
:host .lm-calendar-content > div.status-open {
  background-color: var(--lariv-danger-0);
  color: var(--lariv-danger-0-text);
  font-style: italic;
}
:host .lm-calendar-content > div.status-leave {
  background-color: var(--lariv-selection-0);
  color: var(--lariv-selection-0-text);
}
:host .lm-calendar-content > div.status-holiday,
:host .lm-calendar-content > div.status-off_day {
  background-color: var(--lariv-color-1);
  color: var(--lariv-color-1-text);
  font-style: italic;
}
:host .lm-calendar-content > div.status-absent {
  background-color: var(--lariv-danger-2);
  color: var(--lariv-danger-2-text);
  font-weight: 700;
}
:host .lm-calendar-content > div.is-today {
  outline: 2px solid var(--lm-main-color);
  outline-offset: -2px;
}
.lariv-cal-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.25rem;
}
.lariv-cal-day {
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  color: inherit;
  text-decoration: none;
}
a.lariv-cal-day:hover { text-decoration: underline; }
.lariv-cal-hours {
  font-size: 0.7rem;
  opacity: 0.8;
  font-variant-numeric: tabular-nums;
}
.lariv-cal-badge {
  display: block;
  box-sizing: border-box;
  padding: 0.14rem 0.4rem;
  border-radius: 0.25rem;
  font-size: 0.7rem;
  font-weight: 600;
  line-height: 1.25;
  text-decoration: none;
  color: inherit;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 100%;
}
a.lariv-cal-badge:hover { filter: brightness(0.95); }
.badge-present { background: var(--lariv-success-2); color: var(--lariv-success-2-text); }
.badge-open { background: var(--lariv-danger-1); color: var(--lariv-danger-1-text); font-style: italic; }
.badge-leave { background: var(--lariv-selection-2); color: var(--lariv-selection-2-text); }
.badge-overtime_approved { background: var(--lariv-success-4); color: var(--lariv-success-4-text); font-weight: 700; }
.badge-overtime_pending { background: var(--lariv-selection-1); color: var(--lariv-selection-1-text); border: 1px dashed var(--lariv-selection-4); font-style: italic; }
.badge-holiday,
.badge-off_day { background: var(--lariv-color-2); color: var(--lariv-color-2-text); font-style: italic; }
.badge-weekend,
.badge-pre_joining,
.badge-upcoming { background: var(--lariv-color-1); color: var(--lariv-color-1-text); }
.badge-absent { background: var(--lariv-danger-4); color: var(--lariv-danger-4-text); font-weight: 700; }
[part="legend"] {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem 0.9rem;
  font-size: 0.75rem;
  opacity: 0.85;
}
[part="legend"] .lariv-cal-badge {
  display: inline-block;
}
`;

class LarivCalendar extends HTMLElement {
  static observedAttributes = ["month", "prev-href", "next-href", "today", "week-start", "events", "legend"];

  #instance = null;
  #themeObserver = null;
  #viewObserver = null;
  #mount = null;
  #legendEl = null;
  #enhancing = false;
  #navSeq = 0;

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount === 0) {
      const link = document.createElement("link");
      link.rel = "stylesheet";
      link.href = calendarjsStyleURL();
      this.shadowRoot.appendChild(link);

      const style = document.createElement("style");
      style.textContent = SHADOW_OVERRIDES;
      this.shadowRoot.appendChild(style);

      const actionsSlot = document.createElement("slot");
      actionsSlot.setAttribute("name", "header-actions");
      this.shadowRoot.appendChild(actionsSlot);

      const summarySlot = document.createElement("slot");
      summarySlot.setAttribute("name", "summary");
      this.shadowRoot.appendChild(summarySlot);

      this.#mount = document.createElement("div");
      this.#mount.setAttribute("part", "mount");
      this.shadowRoot.appendChild(this.#mount);

      this.#legendEl = document.createElement("div");
      this.#legendEl.setAttribute("part", "legend");
      this.shadowRoot.appendChild(this.#legendEl);
    }

    this.#themeObserver = new MutationObserver(() => this.#syncTheme());
    this.#themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });

    this.#render();
  }

  disconnectedCallback() {
    this.#themeObserver?.disconnect();
    this.#themeObserver = null;
    this.#viewObserver?.disconnect();
    this.#viewObserver = null;
    this.#instance = null;
  }

  attributeChangedCallback() {
    if (this.isConnected && this.#mount) this.#render();
  }

  #syncTheme() {
    const root = this.#mount?.querySelector(".lm-calendar");
    if (!root) return;
    const isDark = document.documentElement.getAttribute("data-theme") === "dark";
    root.classList.toggle("lm-dark-mode", isDark);
  }

  #render() {
    const { year, month } = parseYearMonth(this.getAttribute("month"));
    const prevHref = this.getAttribute("prev-href") || "";
    const nextHref = this.getAttribute("next-href") || "";
    const todayKey = (this.getAttribute("today") || "").trim() || localTodayKey();
    const weekStart = ((Number(this.getAttribute("week-start")) || 0) % 7 + 7) % 7;
    const events = parseJSONAttr(this.getAttribute("events"), []);
    const legend = parseJSONAttr(this.getAttribute("legend"), []);

    const byDate = new Map();
    for (const item of events) {
      if (item && typeof item.date === "string") byDate.set(item.date, item);
    }

    this.#viewObserver?.disconnect();
    this.#mount.innerHTML = "";

    const opts = {
      type: "inline",
      grid: true,
      footer: false,
      wheel: false,
      startingDay: weekStart,
      value: `${year}-${pad2(month)}-01`,
      data: events.map((e) => ({ date: e.date })),
    };

    this.#instance = Calendar(this.#mount, opts);
    this.#syncTheme();
    this.#wireNavigation(prevHref, nextHref);
    this.#enhanceCells(byDate, todayKey);

    const content = this.#mount.querySelector(".lm-calendar-content");
    if (content) {
      this.#viewObserver = new MutationObserver(() => {
        if (this.#enhancing) return;
        this.#enhanceCells(byDate, todayKey);
      });
      this.#viewObserver.observe(content, { childList: true });
    }

    // Legend
    this.#legendEl.innerHTML = "";
    this.#legendEl.hidden = legend.length === 0;
    for (const item of legend) {
      if (!item || !item.label) continue;
      const badge = document.createElement("span");
      badge.className = item.kind ? `lariv-cal-badge badge-${item.kind}` : "lariv-cal-badge";
      badge.textContent = item.label;
      this.#legendEl.appendChild(badge);
    }
  }

  #wireNavigation(prevHref, nextHref) {
    const buttons = this.#mount.querySelectorAll(".lm-calendar-navigation button");
    if (buttons.length < 2) return;
    const [prevBtn, nextBtn] = buttons;
    prevBtn.textContent = "‹";
    prevBtn.setAttribute("aria-label", "Previous month");
    nextBtn.textContent = "›";
    nextBtn.setAttribute("aria-label", "Next month");

    if (prevHref) {
      prevBtn.addEventListener("click", (e) => {
        if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
        e.preventDefault();
        e.stopImmediatePropagation();
        this.#loadMonth(prevHref);
      }, { capture: true });
    } else {
      prevBtn.addEventListener("click", () => this.#emitMonthChange());
    }
    if (nextHref) {
      nextBtn.addEventListener("click", (e) => {
        if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
        e.preventDefault();
        e.stopImmediatePropagation();
        this.#loadMonth(nextHref);
      }, { capture: true });
    } else {
      nextBtn.addEventListener("click", () => this.#emitMonthChange());
    }
  }

  async #loadMonth(href) {
    if (!href || !href.startsWith("/") || href.startsWith("//")) return;
    const dest = new URL(href, location.href);
    if (dest.origin !== location.origin) {
      location.assign(dest.toString());
      return;
    }
    const seq = ++this.#navSeq;
    let result;
    try {
      result = await fetchFragment(dest.toString(), { method: "GET" });
    } catch {
      if (seq === this.#navSeq) location.assign(dest.toString());
      return;
    }
    if (seq !== this.#navSeq || !this.isConnected) return;
    if (!result) return;
    if (result.status < 200 || result.status >= 300) {
      location.assign(dest.toString());
      return;
    }
    const next = result.nodes.reduce((found, node) => {
      if (found || node.nodeType !== 1) return found;
      if (node.localName === "lariv-calendar") return node;
      return node.querySelector("lariv-calendar");
    }, null);
    if (!next) {
      location.assign(dest.toString());
      return;
    }
    this.replaceWith(next);
    history.pushState({ larivNav: true }, "", dest.toString());
  }

  #emitMonthChange() {
    const container = this.#mount.querySelector(".lm-calendar-container");
    if (container?.getAttribute("data-view") !== "days") return;
    const labels = this.#mount.querySelectorAll(".lm-calendar-labels button");
    if (labels.length < 2) return;
    const mIdx = Helpers.months.indexOf(labels[0].textContent.trim());
    const yr = Number(labels[1].textContent.trim());
    if (mIdx >= 0 && yr > 0) {
      const val = `${yr}-${pad2(mIdx + 1)}`;
      this.dispatchEvent(new CustomEvent("lariv-calendar-change", {
        bubbles: true,
        composed: true,
        detail: { month: val, year: yr, monthNumber: mIdx + 1 },
      }));
    }
  }

  #enhanceCells(byDate, todayKey) {
    const container = this.#mount.querySelector(".lm-calendar-container");
    if (container && container.getAttribute("data-view") !== "days") return;
    const labels = this.#mount.querySelectorAll(".lm-calendar-labels button");
    if (labels.length < 2) return;
    const mIdx = Helpers.months.indexOf(labels[0].textContent.trim());
    const year = Number(labels[1].textContent.trim());
    if (mIdx < 0 || !year) return;
    const month = mIdx + 1;

    const cells = this.#mount.querySelectorAll(".lm-calendar-content > div");
    this.#enhancing = true;
    try {
      for (const cell of cells) {
        if (cell.getAttribute("data-grey") === "true") continue;
        if (cell.querySelector(".lariv-cal-head")) continue;
        const rawText = (cell.textContent || "").trim();
        const d = Number(rawText);
        if (!Number.isInteger(d) || d < 1 || d > 31) continue;

        const dateKey = `${year}-${pad2(month)}-${pad2(d)}`;
        const info = byDate.get(dateKey) || {};
        cell.dataset.date = dateKey;
        if (info.status) {
          cell.dataset.status = info.status;
          cell.classList.add(`status-${info.status}`);
        }
        if (dateKey === todayKey) cell.classList.add("is-today");

        cell.textContent = "";
        const head = document.createElement("div");
        head.className = "lariv-cal-head";
        let dayEl;
        if (info.href) {
          dayEl = document.createElement("a");
          dayEl.href = info.href;
          dayEl.addEventListener("click", (e) => {
            e.stopPropagation();
            handleInternalNav(e, info.href);
          });
        } else {
          dayEl = document.createElement("span");
        }
        dayEl.className = "lariv-cal-day";
        dayEl.textContent = String(d);
        head.appendChild(dayEl);

        if (info.hours) {
          const hrs = document.createElement("span");
          hrs.className = "lariv-cal-hours";
          hrs.textContent = info.hours;
          head.appendChild(hrs);
        }
        cell.appendChild(head);

        const badges = Array.isArray(info.badges) ? info.badges : [];
        for (const b of badges) {
          if (!b || !b.label) continue;
          let el;
          if (b.href) {
            el = document.createElement("a");
            el.href = b.href;
            el.addEventListener("click", (e) => {
              e.stopPropagation();
              handleInternalNav(e, b.href);
            });
          } else {
            el = document.createElement("span");
          }
          el.className = b.kind ? `lariv-cal-badge badge-${b.kind}` : "lariv-cal-badge";
          el.title = b.label;
          el.textContent = b.label;
          cell.appendChild(el);
        }
      }
    } finally {
      this.#enhancing = false;
    }
  }
}

if (!customElements.get("lariv-calendar")) customElements.define("lariv-calendar", LarivCalendar);
