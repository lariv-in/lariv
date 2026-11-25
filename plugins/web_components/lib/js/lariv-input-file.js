import { LarivInputText } from "./lariv-input-text.js";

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

class LarivInputFile extends LarivInputText {
  static controlType = "file";

  constructor() {
    super();
    // The enclosing lariv-form dispatches this while the request body is being sent.
    this.addEventListener("lariv-upload-progress", (event) => this.#renderUpload(event.detail));
  }

  controlHTML() {
    return `${super.controlHTML()}
<div part="upload" hidden>
  <div part="upload-track" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow="0"><div part="upload-bar"></div></div>
  <div part="upload-text"></div>
</div>`;
  }

  controlStyle() {
    return `[part="control"] {
  height: auto;
  min-height: 2.5rem;
  padding: 0.25rem 0.75rem 0.25rem 0.25rem;
  font-weight: 400;
  cursor: pointer;
}
[part="control"]::file-selector-button {
  margin-inline-end: 0.75rem;
  padding: 0.375rem 0.875rem;
  border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent);
  border-radius: 0.25rem;
  background: color-mix(in srgb, var(--lariv-base-content, #18181b) 8%, transparent);
  color: var(--lariv-base-content, #18181b);
  font: inherit;
  font-size: 0.8125rem;
  font-weight: 600;
  cursor: pointer;
  transition: background-color 150ms ease;
}
:host-context([data-theme="dark"]) [part="control"]::file-selector-button {
  border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent);
  color: var(--lariv-base-content, #a6adbb);
}
[part="control"]::file-selector-button:hover {
  background: color-mix(in srgb, var(--lariv-base-content, #18181b) 14%, transparent);
}
[part="control"]:disabled,
[part="control"]:disabled::file-selector-button {
  opacity: 0.5;
  cursor: not-allowed;
}
[part="upload"] { margin-top: 0.375rem; }
[part="upload"][hidden] { display: none; }
[part="upload-track"] { height: 0.375rem; border-radius: 9999px; overflow: hidden; background: color-mix(in srgb, var(--lariv-base-content, #18181b) 12%, transparent); }
[part="upload-bar"] { height: 100%; width: 0%; background: var(--lariv-primary, #422ad5); transition: width 120ms linear; }
[part="upload-text"] { margin-top: 0.25rem; font-size: 0.75rem; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); }
:host-context([data-theme="dark"]) [part="upload-text"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent); }`;
  }

  #renderUpload({ loaded, total }) {
    const upload = this.shadowRoot?.querySelector('[part="upload"]');
    if (!upload || !total) return;
    const pct = Math.min(100, Math.floor((loaded * 100) / total));
    upload.hidden = false;
    upload.querySelector('[part="upload-track"]').setAttribute("aria-valuenow", String(pct));
    upload.querySelector('[part="upload-bar"]').style.width = `${pct}%`;
    upload.querySelector('[part="upload-text"]').textContent = pct >= 100
      ? "Upload sent, waiting for the server"
      : `Uploading ${pct}% (${formatBytes(loaded)} of ${formatBytes(total)})`;
  }
}

if (!customElements.get("lariv-input-file")) customElements.define("lariv-input-file", LarivInputFile);
