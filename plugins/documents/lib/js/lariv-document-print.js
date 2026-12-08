import { LarivButtonSubmit } from "./lariv-button-submit.js";

export class LarivDocumentPrintButton extends LarivButtonSubmit {
  static buttonType = "button";
  static defaultLabel = "";
  static observedAttributes = ["disabled"];

  #iframe = null;

  onClick(e) {
    if (this.hasAttribute("disabled")) {
      e.preventDefault();
      return;
    }
    this.#print();
  }

  disconnectedCallback() {
    if (this.#iframe) {
      this.#iframe.remove();
      this.#iframe = null;
    }
  }

  #print() {
    const src = this.getAttribute("src");
    const button = this.shadowRoot?.querySelector('[part="button"]');
    if (!src || !button) return;

    button.disabled = true;
    if (this.#iframe) {
      this.#iframe.remove();
      this.#iframe = null;
    }

    const iframe = document.createElement("iframe");
    iframe.setAttribute("aria-hidden", "true");
    iframe.style.position = "fixed";
    iframe.style.left = "-9999px";
    iframe.style.top = "0";
    iframe.style.width = "210mm";
    iframe.style.height = "297mm";
    iframe.style.border = "0";
    iframe.style.opacity = "0";
    iframe.style.pointerEvents = "none";

    const cleanup = () => {
      if (button) {
        button.disabled = this.hasAttribute("disabled");
      }
    };

    const waitForReady = async () => {
      const win = iframe.contentWindow;
      const doc = iframe.contentDocument;
      if (!win || !doc) return;

      if (doc.fonts?.ready) {
        await doc.fonts.ready;
      }

      const isPaged =
        win.pagedjsRendered ||
        doc.documentElement?.dataset?.pagedjsRendered === "true" ||
        Boolean(win.PagedPolyfill || win.PagedConfig || doc.querySelector('script[src*="paged"]'));

      if (isPaged && !win.pagedjsRendered && doc.documentElement?.dataset?.pagedjsRendered !== "true") {
        await new Promise((resolve) => {
          let settled = false;
          const done = () => {
            if (settled) return;
            settled = true;
            resolve();
          };
          win.addEventListener("pagedjs:rendered", done, { once: true });
          if (win.Paged?.Handler && win.Paged?.registerHandlers) {
            class PrintReadyHandler extends win.Paged.Handler {
              afterRendered() {
                done();
              }
            }
            win.Paged.registerHandlers(PrintReadyHandler);
          }
          if (doc.querySelector(".pagedjs_pages") && win.PagedConfig?.auto !== false) {
            done();
          }
        });
      }

      await new Promise((resolve) => {
        win.requestAnimationFrame(() => win.requestAnimationFrame(resolve));
      });
    };

    iframe.addEventListener(
      "load",
      async () => {
        try {
          await waitForReady();
          cleanup();
          iframe.contentWindow?.focus();
          iframe.contentWindow?.print();
        } catch {
          cleanup();
        }
      },
      { once: true }
    );
    iframe.addEventListener("error", cleanup, { once: true });

    this.#iframe = iframe;
    iframe.src = src;
    document.body.appendChild(iframe);
  }
}

if (!customElements.get("lariv-document-print-button")) {
  customElements.define("lariv-document-print-button", LarivDocumentPrintButton);
}
