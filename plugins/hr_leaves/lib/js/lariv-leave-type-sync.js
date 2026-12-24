export class LarivLeaveTypeSync extends HTMLElement {
  #form = null;
  #abort = null;

  #onSelectionChanged = (e) => {
    const name = e.detail?.name;
    if (name === "applied_by_id" || name === "day_part") {
      this.#refresh();
    }
  };

  #onChange = (e) => {
    const name = e.target?.getAttribute?.("name");
    if (name === "start_date" || name === "end_date") {
      this.#refresh();
    }
  };

  connectedCallback() {
    this.#form = this.closest("lariv-form");
    this.#form?.addEventListener("lariv-selection-changed", this.#onSelectionChanged);
    this.#form?.addEventListener("change", this.#onChange);
  }

  disconnectedCallback() {
    this.#abort?.abort();
    this.#abort = null;
    this.#form?.removeEventListener("lariv-selection-changed", this.#onSelectionChanged);
    this.#form?.removeEventListener("change", this.#onChange);
  }

  async #refresh() {
    const endpoint = this.getAttribute("endpoint");
    if (!endpoint || !this.#form) return;

    const params = new URLSearchParams();
    const userEl = this.#form.querySelector('[name="applied_by_id"]');
    if (userEl && userEl.value) params.set("applied_by_id", userEl.value);
    const startEl = this.#form.querySelector('[name="start_date"]');
    if (startEl && startEl.value) params.set("start_date", startEl.value);
    const endEl = this.#form.querySelector('[name="end_date"]');
    if (endEl && endEl.value) params.set("end_date", endEl.value);
    const dayPartEl = this.#form.querySelector('lariv-input-select[name="day_part"]');
    if (dayPartEl && dayPartEl.value) params.set("day_part", dayPartEl.value);

    this.#abort?.abort();
    const controller = new AbortController();
    this.#abort = controller;

    try {
      const sep = endpoint.includes("?") ? "&" : "?";
      const res = await fetch(`${endpoint}${sep}${params.toString()}`, {
        method: "GET",
        headers: { Accept: "application/json" },
        signal: controller.signal,
      });
      if (!res.ok) return;
      const data = await res.json();
      if (controller.signal.aborted) return;
      this.#applyOptions(Array.isArray(data?.options) ? data.options : []);
      const hasUser = !userEl || Boolean(userEl.value);
      const hasStartDate = Boolean(startEl && startEl.value);
      this.#applyWorkingDays(data?.working_days, hasStartDate && hasUser);
    } catch (err) {
      if (err?.name !== "AbortError") {
        // Keep existing options if the refresh request fails transiently.
      }
    }
  }

  #applyOptions(options) {
    const leaveSelect = this.#form?.querySelector('lariv-input-select[name="leave_type"]');
    if (!leaveSelect) return;
    const current = leaveSelect.value || "";

    const placeholder = document.createElement("option");
    placeholder.value = "";
    placeholder.textContent = "-";
    const nodes = [placeholder];
    let matched = null;
    for (const opt of options) {
      const el = document.createElement("option");
      el.value = String(opt.code ?? "");
      el.textContent = String(opt.label ?? opt.code ?? "");
      if (opt.description) el.setAttribute("description", String(opt.description));
      if (el.value === current && current !== "") matched = el;
      nodes.push(el);
    }
    leaveSelect.replaceChildren(...nodes);
    if (!matched) {
      leaveSelect.removeAttribute("display");
      leaveSelect.value = "";
    } else {
      leaveSelect.setAttribute("display", matched.textContent);
      leaveSelect.value = current;
    }
  }

  #applyWorkingDays(workingDays, show) {
    const el = this.#form?.querySelector("[data-leave-working-days]");
    if (!el) return;
    if (!show) {
      el.textContent = "-";
      return;
    }
    const n = Number(workingDays);
    if (!Number.isFinite(n)) {
      el.textContent = "-";
      return;
    }
    el.textContent = Math.abs(n - Math.round(n)) < 1e-6
      ? String(Math.round(n))
      : n.toFixed(2).replace(/\.?0+$/, "");
  }
}

if (!customElements.get("lariv-leave-type-sync")) {
  customElements.define("lariv-leave-type-sync", LarivLeaveTypeSync);
}
