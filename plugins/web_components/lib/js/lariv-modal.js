class LarivModal extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; }
dialog[part="dialog"] { border: 1px solid #ccc; border-radius: 0.5rem; padding: 1.5rem; max-width: 48rem; }
dialog[part="dialog"]::backdrop { background: rgba(0,0,0,0.4); }
button[part="close"] { position: absolute; top: 0.75rem; right: 0.75rem; cursor: pointer; }
[part="body"] { margin-top: 1rem; }
</style>
<dialog part="dialog" open>
  <button part="close" type="button" aria-label="Close">&times;</button>
  <div part="body"><slot></slot></div>
</dialog>`;
    const dialog = this.shadowRoot.querySelector('[part="dialog"]');
    this.shadowRoot.querySelector('[part="close"]').addEventListener("click", () => this.remove());
    dialog.addEventListener("click", (e) => {
      if (e.target === dialog) this.remove();
    });
  }
}

customElements.define("lariv-modal", LarivModal);
