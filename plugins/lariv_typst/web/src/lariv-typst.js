import { $typst, TypstSnippet } from "@myriaddreamin/typst.ts/dist/esm/contrib/snippet.mjs";
import { CompileFormatEnum } from "@myriaddreamin/typst.ts/dist/esm/compiler.mjs";
import { MemoryAccessModel } from "@myriaddreamin/typst.ts/dist/esm/fs/index.mjs";
import { loadFonts } from "@myriaddreamin/typst.ts/dist/esm/options.init.mjs";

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

// The Go side replaces this literal with the served WASM and font URLs.
const ASSETS = JSON.parse("__LARIV_TYPST_ASSETS__");
const MAIN_PATH = "/main.typ";
const ARGS_PATH = "/args.json";
const encoder = new TextEncoder();

// Packages are resolved only from the bundled files, so a template cannot fetch from the network.
// Registering an access model also stops the default browser package fetcher from being installed.
$typst.use(TypstSnippet.withAccessModel(new MemoryAccessModel()));
$typst.setCompilerInitOptions({
  getModule: () => ASSETS.compiler,
  beforeBuild: [loadFonts(ASSETS.fonts, { assets: false })],
});
$typst.setRendererInitOptions({ getModule: () => ASSETS.renderer });

// The typst.ts instance keeps shadow files and sources in shared state, so compiles run one at a time.
let compileChain = Promise.resolve();
function runExclusive(task) {
  const next = compileChain.then(task);
  compileChain = next.catch(() => {});
  return next;
}

class CompileFailure extends Error {
  constructor(diagnostics) {
    super(diagnostics.length > 0 ? diagnostics.join("\n") : "Typst compilation failed");
    this.name = "CompileFailure";
    this.diagnostics = diagnostics;
  }
}

function assetPath(name) {
  const clean = String(name).replace(/^\/+/, "");
  if (clean === "" || clean.includes("..") || clean.includes("/") || clean.includes("\\")) {
    throw new Error("lariv-typst asset path is invalid");
  }
  return "/" + clean;
}

function decodeBase64(encoded) {
  const binary = atob(encoded);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
  return bytes;
}

async function compile(source, args, assets, format) {
  const compiler = await $typst.getCompiler();
  await compiler.reset();
  await $typst.resetShadow();
  await $typst.mapShadow(ARGS_PATH, encoder.encode(JSON.stringify(args)));
  for (const [name, encoded] of Object.entries(assets)) {
    if (typeof encoded !== "string" || encoded === "") continue;
    await $typst.mapShadow(assetPath(name), decodeBase64(encoded));
  }
  await $typst.addSource(MAIN_PATH, source);
  const { result, diagnostics } = await compiler.compile({
    mainFilePath: MAIN_PATH,
    format,
    diagnostics: "unix",
  });
  if (!result) {
    throw new CompileFailure(diagnostics ?? []);
  }
  return result;
}

async function renderSvg(source, args, assets) {
  const vectorData = await compile(source, args, assets, CompileFormatEnum.vector);
  return $typst.svg({ vectorData });
}

function parseObjectAttr(raw, label) {
  if (raw === null || raw.trim() === "") return {};
  const parsed = JSON.parse(raw);
  if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
    throw new Error(`lariv-typst ${label} must be a JSON object`);
  }
  return parsed;
}

function parseArgs(raw) {
  return parseObjectAttr(raw, "args");
}

function parseAssets(raw) {
  return parseObjectAttr(raw, "assets");
}

const STYLE = `
:host { display: block; margin-block: 0.5rem; font-family: Satoshi, sans-serif; color: #18181b; }
:host([hidden]) { display: none; }
.toolbar { display: flex; justify-content: flex-end; margin-bottom: 0.5rem; }
button { font: inherit; font-size: 0.875rem; font-weight: 700; padding: 0.375rem 0.75rem; border-radius: 0.25rem; border: 1px solid rgb(0 0 0 / 0.2); background: #fff; color: inherit; cursor: pointer; }
button:disabled { opacity: 0.5; cursor: default; }
.status { font-size: 0.875rem; opacity: 0.7; }
.status[hidden], .error[hidden] { display: none; }
.preview { background: #fff; border: 1px solid rgb(0 0 0 / 0.15); border-radius: 0.25rem; overflow: auto; }
.preview:empty { display: none; }
.preview svg { display: block; width: 100%; height: auto; }
.preview iframe { display: block; width: 100%; height: 75vh; border: 0; }
.error { margin: 0.5rem 0 0; color: #b91c1c; font-size: 0.875rem; white-space: pre-wrap; }
`;

class LarivTypst extends HTMLElement {
  static observedAttributes = ["args", "assets", "preview"];

  #generation = 0;
  #pdfGeneration = 0;
  #debounce = null;
  #observer = null;
  #pdfUrl = null;
  #button = null;
  #status = null;
  #preview = null;
  #error = null;

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount === 0) {
      this.shadowRoot.innerHTML = `<style>${STYLE}</style>
<div class="toolbar"><button type="button" part="download" disabled>Download PDF</button></div>
<div class="status" part="status" hidden></div>
<div class="preview" part="preview"></div>
<pre class="error" part="error" hidden></pre>`;
      this.#button = this.shadowRoot.querySelector("[part='download']");
      this.#status = this.shadowRoot.querySelector("[part='status']");
      this.#preview = this.shadowRoot.querySelector("[part='preview']");
      this.#error = this.shadowRoot.querySelector("[part='error']");
      this.#button.addEventListener("click", () => this.#downloadPdf());
    }
    this.#observer = new MutationObserver(() => this.#schedule());
    this.#observer.observe(this, { childList: true, characterData: true, subtree: true });
    this.#schedule(0);
  }

  disconnectedCallback() {
    this.#observer?.disconnect();
    this.#observer = null;
    clearTimeout(this.#debounce);
    this.#debounce = null;
    // Bumping the generation makes any in-flight render or queued compile drop its result.
    this.#generation++;
    this.#revokePdf();
    this.#preview.replaceChildren();
    this.#button.disabled = true;
    this.#setStatus("");
    this.#setError("");
  }

  attributeChangedCallback(name) {
    if ((name === "args" || name === "assets" || name === "preview") && this.isConnected) {
      this.#schedule();
    }
  }

  #schedule(delay = 200) {
    clearTimeout(this.#debounce);
    this.#debounce = setTimeout(() => {
      this.#debounce = null;
      this.#render();
    }, delay);
  }

  async #render() {
    const generation = ++this.#generation;
    const isCurrent = () => generation === this.#generation && this.isConnected;
    let args;
    let assets;
    try {
      args = parseArgs(this.getAttribute("args"));
      assets = parseAssets(this.getAttribute("assets"));
    } catch (err) {
      this.#setError(err.message);
      return;
    }
    const source = this.textContent;
    const isPdfPreview = this.getAttribute("preview") === "pdf";
    this.#setStatus("Compiling...");
    try {
      if (isPdfPreview) {
        const bytes = await runExclusive(() =>
          isCurrent() ? compile(source, args, assets, CompileFormatEnum.pdf) : null,
        );
        if (!isCurrent() || bytes === null) return;
        this.#revokePdf();
        this.#pdfUrl = URL.createObjectURL(new Blob([bytes], { type: "application/pdf" }));
        this.#pdfGeneration = generation;
        const iframe = document.createElement("iframe");
        iframe.src = this.#pdfUrl;
        iframe.title = this.getAttribute("filename") || "PDF preview";
        this.#preview.replaceChildren(iframe);
      } else {
        const svg = await runExclusive(() => (isCurrent() ? renderSvg(source, args, assets) : null));
        if (!isCurrent() || svg === null) return;
        this.#revokePdf();
        this.#preview.innerHTML = svg;
      }
      this.#button.disabled = false;
      this.#setStatus("");
      this.#setError("");
    } catch (err) {
      if (!isCurrent()) return;
      this.#setStatus("");
      this.#setError(err.message);
    }
  }

  async #downloadPdf() {
    const generation = this.#generation;
    const isCurrent = () => generation === this.#generation && this.isConnected;
    const triggerDownload = (url) => {
      const link = document.createElement("a");
      link.href = url;
      link.download = this.getAttribute("filename") || "document.pdf";
      document.body.appendChild(link);
      link.click();
      link.remove();
    };
    if (this.#pdfUrl && this.#pdfGeneration === generation) {
      triggerDownload(this.#pdfUrl);
      return;
    }
    let args;
    let assets;
    try {
      args = parseArgs(this.getAttribute("args"));
      assets = parseAssets(this.getAttribute("assets"));
    } catch (err) {
      this.#setError(err.message);
      return;
    }
    const source = this.textContent;
    this.#button.disabled = true;
    try {
      const bytes = await runExclusive(() =>
        isCurrent() ? compile(source, args, assets, CompileFormatEnum.pdf) : null,
      );
      if (!isCurrent() || bytes === null) return;
      this.#revokePdf();
      this.#pdfUrl = URL.createObjectURL(new Blob([bytes], { type: "application/pdf" }));
      this.#pdfGeneration = generation;
      triggerDownload(this.#pdfUrl);
    } catch (err) {
      if (!isCurrent()) return;
      this.#setError(err.message);
    } finally {
      if (isCurrent()) this.#button.disabled = false;
    }
  }

  #revokePdf() {
    if (this.#pdfUrl) {
      URL.revokeObjectURL(this.#pdfUrl);
      this.#pdfUrl = null;
    }
    this.#pdfGeneration = 0;
  }

  #setStatus(text) {
    this.#status.textContent = text;
    this.#status.hidden = text === "";
  }

  #setError(text) {
    this.#error.textContent = text;
    this.#error.hidden = text === "";
  }
}

if (!customElements.get("lariv-typst")) customElements.define("lariv-typst", LarivTypst);
