const phaseLabels = {
  extracting: "Extracting archive",
  syncing: "Syncing directory",
  done: "Finished",
  failed: "Failed",
};

function formatBytes(n) {
  if (!Number.isFinite(n) || n < 1024) return `${n || 0} B`;
  const units = ["KB", "MB", "GB", "TB"];
  let value = n / 1024;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit += 1;
  }
  return `${value.toFixed(1)} ${units[unit]}`;
}

// lariv-zip-progress shows the server side of an archive sync. It sits in the upload form, is
// hidden until the form submits, and then follows the sync's server-sent events until the form
// is replaced by the result.
class LarivZipProgress extends HTMLElement {
  #source = null;
  #form = null;
  #start = () => this.#begin();

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (!this.shadowRoot.childElementCount) {
      this.shadowRoot.innerHTML = `<style>
:host { display: block; margin-block: 0.25rem; font-family: Satoshi, sans-serif; color: var(--lariv-base-content, #18181b); }
:host([hidden]) { display: none; }
[part="phase"] { font-size: 0.875rem; font-weight: 700; }
[part="track"] { height: 0.5rem; margin-block: 0.375rem; border-radius: 9999px; overflow: hidden; background: color-mix(in srgb, var(--lariv-base-content, #18181b) 12%, transparent); }
[part="bar"] { height: 100%; width: 0%; background: var(--lariv-primary, #422ad5); transition: width 150ms linear; }
[part="detail"], [part="note"] { font-size: 0.8125rem; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); }
:host-context([data-theme="dark"]) [part="detail"], :host-context([data-theme="dark"]) [part="note"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent); }
</style>
<div part="phase"></div>
<div part="track" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow="0"><div part="bar"></div></div>
<div part="detail"></div>
<div part="note">Large files hold the bar still until they finish.</div>`;
    }
    this.#form = this.closest("lariv-form");
    this.#form?.addEventListener("lariv-form-submitting", this.#start);
  }

  disconnectedCallback() {
    this.#form?.removeEventListener("lariv-form-submitting", this.#start);
    this.#form = null;
    this.#close();
  }

  #begin() {
    const url = this.getAttribute("progress-url");
    this.hidden = false;
    this.#close();
    this.#render({ phase: "extracting", archive_bytes: 0, archive_total: 0, entries: 0, extracted_bytes: 0 });
    if (!url) return;
    this.#source = new EventSource(url);
    this.#source.addEventListener("progress", (event) => {
      const ev = JSON.parse(event.data);
      this.#render(ev);
      if (ev.phase === "done" || ev.phase === "failed") this.#close();
    });
  }

  #close() {
    if (this.#source) {
      this.#source.close();
      this.#source = null;
    }
  }

  #render(ev) {
    let pct = ev.archive_total > 0
      ? Math.min(100, Math.floor((ev.archive_bytes * 100) / ev.archive_total))
      : 0;
    let detailText = `${ev.entries || 0} entries, ${formatBytes(ev.extracted_bytes)} extracted, ${pct}% of the archive read`;
    if (ev.phase === "syncing") {
      pct = ev.sync_total > 0
        ? Math.min(100, Math.floor((ev.sync_processed * 100) / ev.sync_total))
        : 100;
      detailText = ev.sync_total > 0
        ? `${ev.sync_processed || 0} / ${ev.sync_total} changes staged${ev.sync_path ? `: ${ev.sync_path}` : ""}`
        : "Comparing directory contents";
    } else if (ev.phase === "done") {
      pct = 100;
    } else if (ev.phase === "failed") {
      detailText = ev.error || "The archive could not be synced.";
    }
    this.shadowRoot.querySelector('[part="phase"]').textContent = phaseLabels[ev.phase] || "Working";
    const track = this.shadowRoot.querySelector('[part="track"]');
    track.setAttribute("aria-valuenow", String(pct));
    this.shadowRoot.querySelector('[part="bar"]').style.width = `${pct}%`;
    this.shadowRoot.querySelector('[part="detail"]').textContent = detailText;
  }
}

if (!customElements.get("lariv-zip-progress")) customElements.define("lariv-zip-progress", LarivZipProgress);
