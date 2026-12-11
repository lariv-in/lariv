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

class LarivModal extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; font-family: Satoshi, sans-serif; }
[part="dialog"] { box-sizing: border-box; width: min(56rem, calc(100vw - 2rem)); max-width: calc(100vw - 2rem); max-height: calc(100dvh - 2rem); margin: auto; overflow: auto; border: 1px solid var(--lariv-base-300, #e5e6e6); border-radius: 1rem; padding: 1.5rem; background: var(--lariv-base-200, #f2f2f2); color: var(--lariv-base-content, #1f2937); box-shadow: 0 25px 50px rgb(0 0 0 / 0.25); }
:host-context([data-theme="dark"]) [part="dialog"] { border-color: var(--lariv-base-300, #15191e); background: var(--lariv-base-200, #191e24); color: var(--lariv-base-content, #a6adbb); }
[part="dialog"]::backdrop { background: rgb(0 0 0 / 0.4); }
[part="close"] { position: absolute; top: 0.75rem; right: 0.75rem; width: 2rem; height: 2rem; padding: 0; border-radius: 9999px; border: 1px solid var(--lariv-error, #f87272); background: transparent; color: var(--lariv-error, #f87272); cursor: pointer; font-size: 1.25rem; line-height: 1; }
[part="close"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #1f2937) 10%, transparent); }
[part="body"] { margin-top: 2rem; }
</style>
<dialog part="dialog">
  <button part="close" type="button" aria-label="Close">&times;</button>
  <div part="body"><slot></slot></div>
</dialog>`;
    const dialog = this.shadowRoot.querySelector('[part="dialog"]');
    let removed = false;
    const dismiss = () => {
      if (removed) return;
      removed = true;
      this.remove();
    };
    this.shadowRoot.querySelector('[part="close"]').addEventListener("click", dismiss);
    const isBackdropEvent = (e) => {
      if (e.target !== dialog) return false;
      const rect = dialog.getBoundingClientRect();
      return (
        e.clientX < rect.left ||
        e.clientX > rect.right ||
        e.clientY < rect.top ||
        e.clientY > rect.bottom
      );
    };
    let backdropDown = false;
    dialog.addEventListener("pointerdown", (e) => {
      backdropDown = e.button === 0 && isBackdropEvent(e);
    });
    dialog.addEventListener("pointercancel", () => {
      backdropDown = false;
    });
    dialog.addEventListener("click", (e) => {
      const shouldDismiss = backdropDown && isBackdropEvent(e);
      backdropDown = false;
      if (shouldDismiss) dismiss();
    });
    dialog.addEventListener("cancel", (e) => {
      e.preventDefault();
      dismiss();
    });
    dialog.showModal();
    requestAnimationFrame(() => {
      const firstInput = this.querySelector(
        'lariv-input-text, lariv-input-select, lariv-input-date, lariv-input-time, lariv-input-datetime, lariv-input-textarea, lariv-input-number, lariv-input-duration, input:not([type="hidden"]), select, textarea'
      );
      if (!firstInput) return;
      const inner = firstInput.shadowRoot?.querySelector('[part="control"], input, select, textarea');
      if (inner && typeof inner.focus === "function") inner.focus();
      else if (typeof firstInput.focus === "function") firstInput.focus();
    });
  }
}

if (!customElements.get("lariv-modal")) customElements.define("lariv-modal", LarivModal);
