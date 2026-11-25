import "./lariv-modal.js";
import { fetchFragment } from "./lariv-runtime.js";
import { LarivButtonSubmit } from "./lariv-button-submit.js";

/**
 * A button that acts on the rows selected in its enclosing <lariv-selection>.
 *
 * mode="download" navigates to href with each selected value as an id query param. An attachment
 *   response downloads without leaving the page.
 * mode="modal" fetches href with the ids as query params and appends the result to the body,
 *   the same way <lariv-button-modal> does.
 * mode="post" sends the ids as form fields to href and appends the response to the body.
 *
 * The button stays disabled until the selection holds at least one value.
 */
export class LarivSelectionAction extends LarivButtonSubmit {
  static buttonType = "button";
  static defaultLabel = "";

  connectedCallback() {
    super.connectedCallback();
    const holder = this.closest("lariv-selection");
    this.toggleAttribute("disabled", !holder?.value?.length);
  }

  prepareButton() {
    const style = document.createElement("style");
    style.textContent = `:host([disabled]) [part="button"] { opacity: 0.5; pointer-events: none; }`;
    this.shadowRoot.prepend(style);
  }

  async onClick() {
    if (this.hasAttribute("disabled")) return;
    const ids = this.closest("lariv-selection")?.value ?? [];
    if (!ids.length) return;
    const href = this.getAttribute("href");
    if (!href) return;

    const mode = this.getAttribute("mode") || "download";
    if (mode === "download") {
      location.assign(withIDs(href, ids));
      return;
    }
    if (mode === "modal") {
      const result = await fetchFragment(withIDs(href, ids), { method: "GET" });
      if (!result) return;
      for (const node of result.nodes) document.body.appendChild(node);
      return;
    }
    if (mode === "post") {
      const fd = new FormData();
      for (const id of ids) fd.append("id", id);
      const result = await fetchFragment(href, { method: "POST", body: fd });
      if (!result) return;
      for (const node of result.nodes) document.body.appendChild(node);
    }
  }
}

function withIDs(href, ids) {
  const url = new URL(href, location.href);
  for (const id of ids) url.searchParams.append("id", id);
  return url.toString();
}

if (!customElements.get("lariv-selection-action")) customElements.define("lariv-selection-action", LarivSelectionAction);
