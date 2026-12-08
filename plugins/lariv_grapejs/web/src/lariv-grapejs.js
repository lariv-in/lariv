// The Go side replaces this literal with the served GrapesJS CSS and JS URLs.
const ASSETS = JSON.parse("__LARIV_GRAPEJS_ASSETS__");

const CSS_LINK_ID = "lariv-grapejs-css";
const LIB_SCRIPT_ID = "lariv-grapejs-lib";
const STYLE_ID = "lariv-grapejs-style";

let grapesPromise = null;

function ensureStylesheet() {
  if (ASSETS && ASSETS.css && !document.getElementById(CSS_LINK_ID)) {
    const link = document.createElement("link");
    link.id = CSS_LINK_ID;
    link.rel = "stylesheet";
    link.href = ASSETS.css;
    document.head.appendChild(link);
  }
  if (!document.getElementById(STYLE_ID)) {
    const style = document.createElement("style");
    style.id = STYLE_ID;
    style.textContent = `
html, body { height: 100%; margin: 0; background: var(--gjs-primary-color, #444); }
lariv-grapejs { display: flex; flex-direction: column; height: 100vh; background: var(--gjs-primary-color, #444); }
.gjs-builder-bar { display: flex; align-items: center; gap: 0.75rem; padding: 0.5rem 1rem; border-bottom: 1px solid rgba(255,255,255,0.12); background: var(--gjs-primary-color, #444); flex-shrink: 0; color: #fff; font-family: var(--gjs-main-font, system-ui, sans-serif); }
.gjs-builder-bar-actions { margin-left: auto; display: flex; align-items: center; gap: 0.75rem; }
.gjs-builder-path { font-size: 0.875rem; opacity: 0.7; }
.gjs-builder-label { font-size: 0.875rem; opacity: 0.8; }
.gjs-builder-save-status { font-size: 0.875rem; opacity: 0.7; min-width: 4rem; text-align: right; }
.gjs-builder-theme-group { display: flex; align-items: center; gap: 0.5rem; }
.gjs-builder-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 0.35rem;
  padding: 0.35rem 0.85rem;
  font-family: var(--gjs-main-font, system-ui, sans-serif);
  font-size: 0.8125rem;
  font-weight: 500;
  line-height: 1.25;
  border-radius: 4px;
  border: 1px solid transparent;
  cursor: pointer;
  text-decoration: none;
  white-space: nowrap;
  transition: background-color 0.15s ease, border-color 0.15s ease, filter 0.15s ease, opacity 0.15s ease;
}
.gjs-builder-btn:disabled { opacity: 0.55; cursor: not-allowed; }
.gjs-builder-btn-outline {
  color: var(--gjs-font-color, #ddd);
  background: transparent;
  border-color: var(--gjs-light-border, rgba(255,255,255,0.25));
}
.gjs-builder-btn-outline:hover {
  background: var(--gjs-main-light-color, rgba(255,255,255,0.1));
  color: var(--gjs-font-color-active, #fff);
}
.gjs-builder-btn-primary {
  color: #fff;
  background: var(--gjs-color-highlight, #3b97e3);
  border-color: var(--gjs-color-highlight, #3b97e3);
}
.gjs-builder-btn-primary:hover:not(:disabled) { filter: brightness(1.08); }
.gjs-builder-select {
  appearance: none;
  -webkit-appearance: none;
  padding: 0.35rem 1.75rem 0.35rem 0.65rem;
  font-family: var(--gjs-main-font, system-ui, sans-serif);
  font-size: 0.8125rem;
  color: #fff;
  background-color: var(--gjs-main-dark-color, rgba(0,0,0,0.25));
  background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='12' height='12' viewBox='0 0 12 12'%3E%3Cpath fill='%23fff' d='M2.5 4.5 6 8l3.5-3.5z'/%3E%3C/svg%3E");
  background-repeat: no-repeat;
  background-position: right 0.5rem center;
  background-size: 0.65rem;
  border: 1px solid var(--gjs-light-border, rgba(255,255,255,0.25));
  border-radius: 4px;
  cursor: pointer;
  min-width: 8rem;
}
.gjs-builder-select:hover:not(:disabled) { border-color: rgba(255,255,255,0.4); }
.gjs-builder-select:focus { outline: 2px solid var(--gjs-color-highlight, #3b97e3); outline-offset: 1px; }
.gjs-builder-select:disabled { opacity: 0.55; cursor: wait; }
.gjs-builder-select option { background: var(--gjs-primary-color, #444); color: #fff; }
.gjs-canvas-host { flex: 1; min-height: 0; }
.lariv-region-locked { opacity: 0.92; pointer-events: none; user-select: none; }
`;
    document.head.appendChild(style);
  }
}

function loadGrapesJS() {
  if (window.grapesjs) return Promise.resolve(window.grapesjs);
  if (grapesPromise) return grapesPromise;
  grapesPromise = new Promise((resolve, reject) => {
    const existing = document.getElementById(LIB_SCRIPT_ID);
    if (existing) {
      existing.addEventListener("load", () => resolve(window.grapesjs), { once: true });
      existing.addEventListener("error", () => reject(new Error("failed to load GrapesJS script")), { once: true });
      return;
    }
    const script = document.createElement("script");
    script.id = LIB_SCRIPT_ID;
    script.src = ASSETS && ASSETS.js ? ASSETS.js : "";
    script.async = true;
    script.addEventListener("load", () => {
      if (window.grapesjs) resolve(window.grapesjs);
      else reject(new Error("GrapesJS global not defined after script load"));
    }, { once: true });
    script.addEventListener("error", () => {
      grapesPromise = null;
      reject(new Error("failed to load GrapesJS script"));
    }, { once: true });
    document.head.appendChild(script);
  });
  return grapesPromise;
}

function themeById(themes, id) {
  if (!id) return null;
  for (let i = 0; i < (themes || []).length; i++) {
    if (themes[i].id === id) return themes[i];
  }
  return null;
}

function applyHeaderHeadHtml(editor, headHtml) {
  if (!headHtml) return;
  const frame = editor && editor.Canvas && editor.Canvas.getFrameEl && editor.Canvas.getFrameEl();
  const doc = frame && frame.contentDocument;
  if (!doc || !doc.head) return;
  Array.from(doc.querySelectorAll("[data-lariv-header-head]")).forEach((n) => {
    if (n.parentNode) n.parentNode.removeChild(n);
  });
  const tpl = doc.createElement("template");
  tpl.innerHTML = headHtml;
  Array.from(tpl.content.childNodes).forEach((node) => {
    const clone = node.cloneNode(true);
    if (clone.nodeType === 1) clone.setAttribute("data-lariv-header-head", "");
    doc.head.appendChild(clone);
  });
}

function applyPageCssToCanvas(editor, css) {
  const frame = editor && editor.Canvas && editor.Canvas.getFrameEl && editor.Canvas.getFrameEl();
  const doc = frame && frame.contentDocument;
  if (!doc || !doc.head) return;
  Array.from(doc.querySelectorAll("[data-lariv-page-css]")).forEach((n) => {
    if (n.parentNode) n.parentNode.removeChild(n);
  });
  const trimmed = (css || "").trim();
  if (!trimmed) return;
  const style = doc.createElement("style");
  style.setAttribute("data-lariv-page-css", "");
  style.textContent = trimmed;
  doc.head.appendChild(style);
}

function clearProjectStyles(data) {
  if (!data || typeof data !== "object") return data;
  if (Array.isArray(data.styles)) data.styles = [];
  if (Array.isArray(data.pages)) {
    data.pages.forEach((page) => {
      if (page && typeof page === "object" && Array.isArray(page.styles)) page.styles = [];
    });
  }
  return data;
}

function hasRouteRefs(result) {
  return !!(result && (result.header_html || result.footer_html));
}

function buildThreeRegionComponent(result) {
  const header = (result && result.header_html) || "";
  const content = (result && result.content_html) || "";
  const footer = (result && result.footer_html) || "";
  return (
    '<div data-gjs-type="p_website.lariv-region" data-lariv-region="header" class="lariv-region-locked">' +
    header +
    "</div>" +
    '<div data-gjs-type="p_website.lariv-content" data-lariv-region="content">' +
    content +
    "</div>" +
    '<div data-gjs-type="p_website.lariv-region" data-lariv-region="footer" class="lariv-region-locked">' +
    footer +
    "</div>"
  );
}

function refreshRefRegions(editor, refs) {
  if (!refs || !editor) return;
  const wrapper = editor.getWrapper && editor.getWrapper();
  if (!wrapper) return;
  const header = wrapper.find('[data-lariv-region="header"]')[0];
  const footer = wrapper.find('[data-lariv-region="footer"]')[0];
  if (header && refs.header_html !== undefined) {
    header.components(refs.header_html);
  }
  if (footer && refs.footer_html !== undefined) {
    footer.components(refs.footer_html);
  }
}

function getContentHtml(ed) {
  const wrapper = ed.getWrapper && ed.getWrapper();
  if (!wrapper) return ed.getHtml();
  const contentComp = wrapper.find('[data-lariv-region="content"]')[0];
  if (!contentComp) return ed.getHtml();
  return contentComp.components().map((c) => c.toHTML()).join("");
}

function syncNavbarLogos(ed) {
  const wrapper = ed.getWrapper && ed.getWrapper();
  if (!wrapper) return;
  const navs = wrapper.find('[data-gjs-type="p_website.navbar"]');
  if (!navs || !navs.length) return;
  for (let i = 0; i < navs.length; i++) {
    const nav = navs[i];
    if (typeof nav.renderNavbar === "function") nav.renderNavbar();
  }
}

function applyThemeToCanvas(editor, themes, themeId) {
  const frame = editor && editor.Canvas && editor.Canvas.getFrameEl && editor.Canvas.getFrameEl();
  const doc = frame && frame.contentDocument;
  if (!doc || !doc.head) return;
  Array.from(doc.querySelectorAll("[data-lariv-theme]")).forEach((n) => {
    if (n.parentNode) n.parentNode.removeChild(n);
  });
  try {
    doc.defaultView.__larivThemeBound = false;
  } catch {
    // ignore cross-origin or detached view
  }
  const theme = themeById(themes, themeId);
  if (!theme) return;
  (theme.scripts || []).forEach((src) => {
    if (!src) return;
    const script = doc.createElement("script");
    script.src = src;
    script.setAttribute("data-lariv-theme", themeId);
    doc.head.appendChild(script);
  });
  (theme.stylesheets || []).forEach((href) => {
    if (!href) return;
    const link = doc.createElement("link");
    link.rel = "stylesheet";
    link.href = href;
    link.setAttribute("data-lariv-theme", themeId);
    doc.head.appendChild(link);
  });
  if (theme.css) {
    const style = doc.createElement("style");
    if (theme.css_type) style.type = theme.css_type;
    style.setAttribute("data-lariv-theme", themeId);
    style.textContent = theme.css;
    doc.head.appendChild(style);
  }
  if (theme.js) {
    const inline = doc.createElement("script");
    inline.setAttribute("data-lariv-theme", themeId);
    inline.textContent = theme.js;
    (doc.body || doc.head).appendChild(inline);
  }
}

function normalizeBlockProps(props) {
  if (typeof props.onClick === "string") {
    const body = props.onClick;
    props.onClick = function (block, editor) {
      return new Function("block", "editor", body)(block, editor);
    };
  }
  return props;
}

function reviveTraitProps(props) {
  ["createInput", "createLabel", "onEvent", "onUpdate"].forEach((key) => {
    if (typeof props[key] === "string") {
      const body = props[key];
      props[key] = function (p) {
        p = p || {};
        return new Function("trait", "elInput", "component", "event", "label", body)(
          p.trait,
          p.elInput,
          p.component,
          p.event,
          p.label
        );
      };
    }
  });
  if (typeof props.templateInput === "string" && props.templateInput.indexOf("<") !== 0) {
    const body = props.templateInput;
    props.templateInput = function (p) {
      p = p || {};
      return new Function("trait", body)(p.trait);
    };
  }
  return props;
}

function reviveObjectMethods(obj, keys) {
  if (!obj || typeof obj !== "object") return;
  keys.forEach((key) => {
    if (typeof obj[key] === "string") {
      const body = obj[key];
      obj[key] = function () {
        return new Function(body).call(this);
      };
    }
  });
}

function normalizeComponentProps(props) {
  if (typeof props.isComponent === "string") {
    const body = props.isComponent;
    props.isComponent = function (el) {
      return new Function("el", body)(el);
    };
  }
  if (props.model && typeof props.model === "object") {
    reviveObjectMethods(props.model, ["init", "updated", "removed"]);
  }
  if (props.view && typeof props.view === "object") {
    reviveObjectMethods(props.view, ["init", "onRender", "onRemove"]);
  }
  return props;
}

class LarivGrapeJS extends HTMLElement {
  #editor = null;
  #initialized = false;

  connectedCallback() {
    ensureStylesheet();
    if (this.#initialized) return;
    this.#initialized = true;

    let config = {};
    const configScript = this.querySelector('script[data-grapejs-config]');
    if (configScript) {
      try {
        config = JSON.parse(configScript.textContent || "{}");
      } catch (err) {
        console.error("Failed to parse GrapesJS config", err);
      }
      configScript.remove();
    }

    const backHref = this.getAttribute("back-href") || "/dashboard/website";
    const pagePath = this.getAttribute("page-path") || "/";
    let currentThemeId = this.getAttribute("theme") || "";
    const loadURL = this.getAttribute("load-url") || "";
    const storeURL = this.getAttribute("store-url") || "";
    const uploadURL = this.getAttribute("upload-url") || "";
    const themeURL = this.getAttribute("theme-url") || "";

    const registeredBlocks = config.blocks || [];
    const registeredComponents = config.components || [];
    const registeredTraits = config.traits || [];
    const registeredThemes = config.themes || [];
    const dotLottieCDN = config.dotLottieCDN || "";
    const dotLottieAttr = config.dotLottieAttr || "data-lariv-dotlottie";

    window.__larivEnsureDotLottie = function (doc) {
      doc = doc || document;
      if (!doc || !doc.head || !dotLottieCDN) return;
      if (doc.querySelector("script[" + dotLottieAttr + "]")) return;
      if (doc.defaultView && doc.defaultView.customElements && doc.defaultView.customElements.get("dotlottie-wc")) {
        return;
      }
      const s = doc.createElement("script");
      s.type = "module";
      s.src = dotLottieCDN;
      s.setAttribute(dotLottieAttr, "");
      doc.head.appendChild(s);
    };

    this.textContent = "";

    const bar = document.createElement("div");
    bar.className = "gjs-builder-bar";

    const backLink = document.createElement("a");
    backLink.className = "gjs-builder-btn gjs-builder-btn-outline";
    backLink.href = backHref;
    backLink.textContent = "← Back to route";

    const pathSpan = document.createElement("span");
    pathSpan.className = "gjs-builder-path";
    pathSpan.textContent = "Editing " + pagePath;

    const actions = document.createElement("div");
    actions.className = "gjs-builder-bar-actions";

    const themeGroup = document.createElement("div");
    themeGroup.className = "gjs-builder-theme-group";

    const themeLabel = document.createElement("label");
    themeLabel.className = "gjs-builder-label";
    themeLabel.htmlFor = "gjs-theme-select";
    themeLabel.textContent = "Theme";

    const themeSelect = document.createElement("select");
    themeSelect.id = "gjs-theme-select";
    themeSelect.className = "gjs-builder-select";

    const noneOpt = document.createElement("option");
    noneOpt.value = "";
    noneOpt.textContent = "None";
    themeSelect.appendChild(noneOpt);
    registeredThemes.forEach((theme) => {
      const opt = document.createElement("option");
      opt.value = theme.id;
      opt.textContent = theme.label || theme.id;
      themeSelect.appendChild(opt);
    });
    themeSelect.value = currentThemeId;

    themeGroup.append(themeLabel, themeSelect);

    const saveStatus = document.createElement("span");
    saveStatus.id = "gjs-save-status";
    saveStatus.className = "gjs-builder-save-status";
    saveStatus.setAttribute("aria-live", "polite");

    const saveBtn = document.createElement("button");
    saveBtn.type = "button";
    saveBtn.id = "gjs-save-btn";
    saveBtn.className = "gjs-builder-btn gjs-builder-btn-primary";
    saveBtn.textContent = "Save";

    actions.append(themeGroup, saveStatus, saveBtn);
    bar.append(backLink, pathSpan, actions);

    const canvasHost = document.createElement("div");
    canvasHost.id = "gjs";
    canvasHost.className = "gjs-canvas-host";

    this.append(bar, canvasHost);

    loadGrapesJS()
      .then((grapesjs) => {
        if (!this.isConnected) return;

        let pageAuthorCss = "";
        let pendingRefRefresh = null;

        function storeCss(ed) {
          const parts = [];
          if (pageAuthorCss && pageAuthorCss.trim()) parts.push(pageAuthorCss.trim());
          const gjsCss = ed.getCss({ keepUnusedStyles: true }) || "";
          if (gjsCss.trim()) parts.push(gjsCss.trim());
          return parts.join("\n\n");
        }

        const editor = grapesjs.init({
          container: canvasHost,
          height: "100%",
          width: "auto",
          fromElement: false,
          keepUnusedStyles: true,
          assetManager: {
            upload: uploadURL,
            uploadName: "files",
            multiUpload: true,
            autoAdd: true,
            embedAsBase64: false,
            credentials: "include",
          },
          storageManager: {
            type: "remote",
            autosave: true,
            autoload: true,
            stepsBeforeSave: 3,
            options: {
              remote: {
                urlLoad: loadURL,
                urlStore: storeURL,
                onStore: (data, ed) => {
                  syncNavbarLogos(ed);
                  return {
                    data,
                    html: getContentHtml(ed),
                    css: storeCss(ed),
                  };
                },
                onLoad: (result) => {
                  const serverContentHtml = (result && result.content_html) || "";
                  pageAuthorCss = (result && result.content_css) || "";
                  let projectData = result && result.data ? result.data : null;
                  if (projectData && pageAuthorCss) {
                    projectData = clearProjectStyles(projectData);
                  }
                  if (result && hasRouteRefs(result)) {
                    pendingRefRefresh = {
                      header_html: result.header_html || "",
                      footer_html: result.footer_html || "",
                      header_head_html: result.header_head_html || "",
                      content_html: serverContentHtml,
                      content_css: pageAuthorCss,
                    };
                    if (projectData) return projectData;
                    return { pages: [{ name: "Page", component: buildThreeRegionComponent(result) }] };
                  }
                  pendingRefRefresh = null;
                  if (projectData) return projectData;
                  if (result && result.content_html) {
                    return { pages: [{ name: "Page", component: result.content_html }] };
                  }
                  if (result && result.html) {
                    return { pages: [{ name: "Page", component: result.html }] };
                  }
                  return { pages: [{ name: "Page", component: "<h1>New page</h1>" }] };
                },
              },
            },
          },
        });
        this.#editor = editor;

        const tm = editor.TraitManager;
        registeredTraits.forEach((trait) => {
          const id = trait.id;
          const props = Object.assign({}, trait);
          delete props.id;
          tm.addType(id, reviveTraitProps(props));
        });

        const dc = editor.DomComponents;
        registeredComponents.forEach((comp) => {
          const id = comp.id;
          const props = Object.assign({}, comp);
          delete props.id;
          dc.addType(id, normalizeComponentProps(props));
        });

        const bm = editor.BlockManager;
        registeredBlocks.forEach((block) => {
          const id = block.id;
          const props = Object.assign({}, block);
          delete props.id;
          bm.add(id, normalizeBlockProps(props));
        });

        editor.on("load", () => {
          applyThemeToCanvas(editor, registeredThemes, currentThemeId);
          applyPageCssToCanvas(editor, pageAuthorCss);
          syncNavbarLogos(editor);
          if (pendingRefRefresh) {
            applyHeaderHeadHtml(editor, pendingRefRefresh.header_head_html);
            if (pendingRefRefresh.content_css) {
              pageAuthorCss = pendingRefRefresh.content_css;
              applyPageCssToCanvas(editor, pageAuthorCss);
            }
            const wrapper = editor.getWrapper && editor.getWrapper();
            const hasContentRegion = wrapper && wrapper.find('[data-lariv-region="content"]').length;
            if (hasContentRegion) {
              refreshRefRegions(editor, pendingRefRefresh);
            } else if (pendingRefRefresh.content_html !== undefined) {
              editor.setComponents(buildThreeRegionComponent(pendingRefRefresh));
            }
            pendingRefRefresh = null;
          }
        });
        applyThemeToCanvas(editor, registeredThemes, currentThemeId);

        themeSelect.addEventListener("change", () => {
          const next = themeSelect.value || "";
          themeSelect.disabled = true;
          fetch(themeURL, {
            method: "POST",
            credentials: "include",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ theme: next }),
          })
            .then((res) => {
              if (!res.ok) throw new Error("theme save failed");
              currentThemeId = next;
              applyThemeToCanvas(editor, registeredThemes, currentThemeId);
            })
            .catch((err) => {
              console.error("Failed to save theme", err);
              themeSelect.value = currentThemeId || "";
            })
            .finally(() => {
              themeSelect.disabled = false;
            });
        });

        function setSaveStatus(text) {
          saveStatus.textContent = text || "";
        }

        saveBtn.addEventListener("click", () => {
          saveBtn.disabled = true;
          setSaveStatus("Saving…");
          Promise.resolve(editor.store())
            .then(() => setSaveStatus("Saved"))
            .catch((err) => {
              console.error("GrapesJS store failed", err);
              setSaveStatus("Save failed");
            })
            .finally(() => {
              saveBtn.disabled = false;
            });
        });

        window.__gjsEditor = editor;
      })
      .catch((err) => {
        console.error("Failed to initialize GrapesJS", err);
        saveStatus.textContent = "Failed to load editor";
      });
  }

  disconnectedCallback() {
    if (this.#editor && typeof this.#editor.destroy === "function") {
      try {
        this.#editor.destroy();
      } catch {
        // ignore destroy errors during teardown
      }
    }
    this.#editor = null;
  }
}

if (!customElements.get("lariv-grapejs")) {
  customElements.define("lariv-grapejs", LarivGrapeJS);
}
