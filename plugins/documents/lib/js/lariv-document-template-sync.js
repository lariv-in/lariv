export class LarivDocumentTemplateSync extends HTMLElement {
  #seq = 0;

  #onTemplateSelect = async (e) => {
    const target = e.target;
    if (!target || target.getAttribute?.("name") !== "template_id") return;
    const templateId = String(e.detail?.value ?? target.value ?? "").trim();
    const endpoint = (this.getAttribute("endpoint") || "").trim();
    if (!endpoint) return;

    const seq = ++this.#seq;
    const url = new URL(endpoint, location.href);
    if (templateId) {
      url.searchParams.set("template_id", templateId);
    }
    let data;
    try {
      const resp = await fetch(url.toString(), {
        headers: { Accept: "application/json" },
      });
      if (!resp.ok) return;
      data = await resp.json();
    } catch {
      return;
    }
    if (seq !== this.#seq || !data) return;

    const docNumInput = this.querySelector('lariv-input-text[name="document_number"]');
    if (docNumInput && typeof data.document_number === "string") {
      docNumInput.value = data.document_number;
    }
    const tagsInput = this.querySelector('lariv-input-many-to-many[name="tags"]');
    if (tagsInput && Array.isArray(data.tags)) {
      tagsInput.items = data.tags;
    }
    const luaInput = this.querySelector('lariv-input-code-textarea[name="lua_script"]');
    if (luaInput && typeof data.lua_script === "string") {
      luaInput.value = data.lua_script;
    }
    if (typeof data.content === "string") {
      const mdInput = this.querySelector('lariv-document-content-editor lariv-input-code-textarea[language="markdown"]');
      if (mdInput) {
        mdInput.value = data.content;
      }
      const crepeInput = this.querySelector('lariv-document-content-editor lariv-milkdown-crepe[name="content"], lariv-document-content-editor lariv-milkdown[name="content"]');
      if (crepeInput) {
        crepeInput.value = data.content;
      }
    }
  };

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount === 0) {
      this.shadowRoot.innerHTML = `<style>:host { display: block; }</style><slot></slot>`;
    }
    this.addEventListener("lariv-select", this.#onTemplateSelect);
  }

  disconnectedCallback() {
    this.removeEventListener("lariv-select", this.#onTemplateSelect);
  }
}

if (!customElements.get("lariv-document-template-sync")) {
  customElements.define("lariv-document-template-sync", LarivDocumentTemplateSync);
}
