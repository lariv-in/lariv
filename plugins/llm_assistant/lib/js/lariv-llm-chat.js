import "./lariv-button-modal.js";
import { fragmentFromResponse } from "./lariv-runtime.js";

if (!document.querySelector("style[data-lariv-llm-chat]")) {
  const style = document.createElement("style");
  style.dataset.larivLlmChat = "";
  style.textContent = `
lariv-llm-chat [hidden] { display: none !important; }
lariv-llm-chat .llm-md { min-width: 0; overflow-wrap: anywhere; }
lariv-llm-chat .llm-md > :first-child { margin-top: 0; }
lariv-llm-chat .llm-md > :last-child { margin-bottom: 0; }
lariv-llm-chat .llm-md p { margin: 0.375rem 0; }
lariv-llm-chat .llm-md ul, lariv-llm-chat .llm-md ol { margin: 0.375rem 0; padding-left: 1.25rem; }
lariv-llm-chat .llm-md li { margin: 0.125rem 0; }
lariv-llm-chat .llm-md h1, lariv-llm-chat .llm-md h2, lariv-llm-chat .llm-md h3, lariv-llm-chat .llm-md h4 { margin: 0.5rem 0 0.25rem; font-size: 0.95em; font-weight: 600; }
lariv-llm-chat .llm-md pre { white-space: pre-wrap; word-break: break-word; overflow-x: auto; max-width: 100%; margin: 0.375rem 0; padding: 0.5rem; border-radius: 0.375rem; border: 1px solid var(--lariv-base-300, #e5e7eb); font-size: 0.8125rem; box-sizing: border-box; }
lariv-llm-chat .llm-md pre code { white-space: inherit; word-break: inherit; }
lariv-llm-chat .llm-md code { overflow-wrap: anywhere; }
lariv-llm-chat .llm-md table { display: block; max-width: 100%; overflow-x: auto; border-collapse: collapse; margin: 0.375rem 0; box-sizing: border-box; }
lariv-llm-chat .llm-md th, lariv-llm-chat .llm-md td { white-space: nowrap; }
`;
  document.head.appendChild(style);
}

class LarivLLMChat extends HTMLElement {
  static _seq = 0;

  connectedCallback() {
    if (this._init) return;
    this._init = true;

    this._sessionId = parseInt(this.getAttribute("session-id") || "0", 10) || 0;
    this._wsUrl = this.getAttribute("ws-url") || "";
    this._uploadUrl = this.getAttribute("upload-url") || "";
    this._renderMarkdownUrl = this.getAttribute("render-markdown-url") || "";
    this._pendingFiles = [];
    this._liveRawText = "";
    this._mdTimer = null;
    this._mdInFlight = false;

    this._transcript = this.querySelector("[data-transcript]");
    this._liveArea = this.querySelector("[data-live-area]");
    this._hitlArea = this.querySelector("[data-hitl-area]");
    this._input = this.querySelector("[data-input]");
    this._fileInput = this.querySelector("[data-file-input]");
    this._attachBtn = this.querySelector("[data-attach]");
    this._vnodeTarget = this.querySelector("[data-vnode-target]");
    this._vnodePickerBtn = this.querySelector("[data-vnode-picker]");
    if (this._vnodeTarget && this._vnodePickerBtn) {
      const uid = `llm-vnode-picker-target-${++LarivLLMChat._seq}`;
      this._vnodeTarget.id = uid;
      const baseHref = (this._vnodePickerBtn.getAttribute("href") || "/dashboard/filesystem/file-select").split("?")[0];
      this._vnodePickerBtn.setAttribute("href", `${baseHref}?for=${encodeURIComponent(uid)}`);
    }
    this._sendBtn = this.querySelector("[data-send]");
    this._stopBtn = this.querySelector("[data-stop]");
    this._attachDiv = this.querySelector("[data-attachments]");
    this._statusDiv = this.querySelector("[data-status]");
    this._contextLabel = this.querySelector("[data-context-label]");
    this._contextProgressBar = this.querySelector("[data-context-progressbar]");
    this._contextBar = this.querySelector("[data-context-bar]");

    if (this._attachBtn && this._fileInput) {
      this._attachBtn.addEventListener("click", () => this._fileInput.click());
    }
    if (this._vnodeTarget) {
      this._vnodeTarget.addEventListener("lariv-select", (e) => {
        const id = Number.parseInt(e.detail?.value ?? this._vnodeTarget.value, 10);
        if (Number.isFinite(id) && id > 0 && !this._pendingFiles.some((f) => f.id === id)) {
          const name = (e.detail?.display || this._vnodeTarget.getAttribute("display") || "").trim() || `File #${id}`;
          this._pendingFiles.push({ id, name });
          this.#renderPendingFiles();
        }
        this._vnodeTarget.value = "";
        this._vnodeTarget.removeAttribute("display");
      });
    }

    if (this._sendBtn) {
      this._sendBtn.addEventListener("click", () => this.sendMessage());
    }
    if (this._stopBtn) {
      this._stopBtn.addEventListener("click", () => this.stopTurn());
    }
    if (this._input) {
      this._input.addEventListener("keydown", (e) => {
        if (e.key === "Enter" && !e.shiftKey) {
          e.preventDefault();
          this.sendMessage();
        }
      });
    }
    if (this._fileInput) {
      this._fileInput.addEventListener("change", () => this.uploadFiles());
    }

    this.connectWS();
  }

  connectWS() {
    if (!this._wsUrl) return;
    const proto = location.protocol === "https:" ? "wss:" : "ws:";
    const url = `${proto}//${location.host}${this._wsUrl}`;
    this._ws = new WebSocket(url);
    this._ws.addEventListener("open", () => {
      if (this._sessionId > 0) {
        this._ws.send(JSON.stringify({ session_id: this._sessionId, attach: true }));
      }
    });
    this._ws.addEventListener("message", (ev) => {
      try {
        const msg = JSON.parse(ev.data);
        this.handleEvent(msg);
      } catch (_) {}
    });
    this._ws.addEventListener("close", () => {
      setTimeout(() => {
        if (this.isConnected) this.connectWS();
      }, 2000);
    });
  }

  handleEvent(msg) {
    const p = msg.payload || {};
    switch (msg.type) {
      case "session_created":
        this._sessionId = p.session_id;
        this.setAttribute("session-id", String(this._sessionId));
        if (history.replaceState) {
          const u = new URL(location.href);
          u.searchParams.set("session", String(this._sessionId));
          history.replaceState(null, "", u.toString());
        }
        break;
      case "attached":
        this.setRunning(Boolean(p.running));
        if (p.context_usage) this.updateContextUsage(p.context_usage);
        break;
      case "context_usage":
        this.updateContextUsage(p);
        break;
      case "text_delta":
        this.setRunning(true);
        this.collapseWorkGroup();
        this.appendLiveText(p.delta || "");
        break;
      case "thought_delta":
        this.setRunning(true);
        this.setStatus("Thinking...");
        this.appendThoughtDelta(p.delta || "");
        break;
      case "tool_call":
        this.setRunning(true);
        this.setStatus(`Running ${p.name || "tool"}...`);
        this.appendToolCall(p);
        break;
      case "tool_result":
        this.setStatus("");
        this.appendToolResult(p);
        break;
      case "hitl_request":
        this.renderHITL(p);
        break;
      case "hitl_resolved":
        this.resolveHITL(p);
        break;
      case "turn_done":
        this.setRunning(false);
        this.setStatus("");
        this.collapseWorkGroup();
        this.commitLiveToTranscript();
        break;
      case "error":
        this.setRunning(false);
        this.setStatus(p.error || "Error");
        break;
    }
  }

  setRunning(running) {
    if (this._stopBtn) this._stopBtn.hidden = !running;
    if (this._sendBtn) {
      this._sendBtn.hidden = running;
      this._sendBtn.disabled = running;
    }
  }

  setStatus(text) {
    if (this._statusDiv) this._statusDiv.textContent = text;
  }

  updateContextUsage(u) {
    if (!u || typeof u.percent !== "number") return;
    const pct = Math.max(0, Math.min(100, Math.round(u.percent)));
    if (this._contextLabel && u.used != null && u.max != null) {
      this._contextLabel.textContent = `Context: ${u.used} / ${u.max} (${pct}%)`;
    }
    if (this._contextProgressBar) {
      this._contextProgressBar.setAttribute("aria-valuenow", String(pct));
    }
    if (this._contextBar) {
      let color = "var(--lariv-primary, #422ad5)";
      if (u.class === "progress-error") {
        color = "var(--lariv-error, #ef4444)";
      } else if (u.class === "progress-warning") {
        color = "var(--lariv-warning, #f59e0b)";
      }
      this._contextBar.style.width = `${pct}%`;
      this._contextBar.style.background = color;
    }
  }

  appendLiveText(delta) {
    if (!this._liveArea) return;
    if (!this._liveBox) {
      this._liveRawText = "";
      this._liveBox = document.createElement("div");
      this._liveBox.setAttribute("data-role", "assistant");
      this._liveBox.style.cssText = "padding:0.25rem 0;font-size:0.875rem;line-height:1.5;";
      this._liveBody = document.createElement("div");
      this._liveBody.className = "llm-md";
      this._liveBox.append(this._liveBody);
      this._liveArea.appendChild(this._liveBox);
    }
    this._liveRawText += delta;
    if (!this._renderMarkdownUrl) {
      this._liveBody.textContent = this._liveRawText;
      return;
    }
    if (!this._liveBody.innerHTML) {
      this._liveBody.textContent = this._liveRawText;
    }
    this.scheduleLiveMarkdownRender();
  }

  scheduleLiveMarkdownRender() {
    if (this._mdTimer) return;
    this._mdTimer = setTimeout(async () => {
      this._mdTimer = null;
      await this.renderLiveMarkdown();
    }, 150);
  }

  async renderLiveMarkdown() {
    if (!this._renderMarkdownUrl || !this._liveBody || !this._liveRawText) return;
    if (this._mdInFlight) return;
    this._mdInFlight = true;
    const snapshot = this._liveRawText;
    try {
      const res = await fetch(this._renderMarkdownUrl, {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "text/plain; charset=utf-8" },
        body: snapshot,
      });
      if (res.ok && this._liveBody) {
        this._liveBody.innerHTML = await res.text();
      }
    } catch (_) {
    } finally {
      this._mdInFlight = false;
      if (this._liveRawText !== snapshot && this._liveBody) {
        this.scheduleLiveMarkdownRender();
      }
    }
  }

  async commitLiveToTranscript() {
    if (this._mdTimer) {
      clearTimeout(this._mdTimer);
      this._mdTimer = null;
    }
    if (this._liveBox && this._liveRawText && this._renderMarkdownUrl) {
      try {
        const res = await fetch(this._renderMarkdownUrl, {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "text/plain; charset=utf-8" },
          body: this._liveRawText,
        });
        if (res.ok && this._liveBody) {
          this._liveBody.innerHTML = await res.text();
        }
      } catch (_) {}
    }
    if (this._liveBox && this._transcript) {
      const anchor = this._liveArea || null;
      this._transcript.insertBefore(this._liveBox, anchor);
      this._liveBox = null;
      this._liveBody = null;
      this._liveRawText = "";
    }
    this._workDetails = null;
    this._workBody = null;
    this._thoughtBody = null;
    this._thoughtRawText = "";
  }

  ensureWorkGroup() {
    if (this._workBody) return this._workBody;
    if (!this._transcript) return null;
    const details = document.createElement("details");
    details.open = true;
    details.style.cssText = "font-size:0.8125rem;margin-bottom:0.25rem;";
    const summary = document.createElement("summary");
    summary.style.cssText = "cursor:pointer;font-size:0.75rem;opacity:0.7;";
    summary.textContent = "Work";
    const body = document.createElement("div");
    body.style.cssText = "padding:0.375rem 0 0 0.5rem;display:flex;flex-direction:column;gap:0.375rem;border-left:2px solid var(--lariv-base-300, #e5e7eb);";
    details.append(summary, body);
    const anchor = this._liveArea || null;
    this._transcript.insertBefore(details, anchor);
    this._workDetails = details;
    this._workBody = body;
    return body;
  }

  collapseWorkGroup() {
    if (this._workDetails) {
      this._workDetails.open = false;
    }
  }

  appendThoughtDelta(delta) {
    if (!delta) return;
    const work = this.ensureWorkGroup();
    if (!work) return;
    if (!this._thoughtBody) {
      this._thoughtRawText = "";
      const det = document.createElement("details");
      det.open = true;
      const sum = document.createElement("summary");
      sum.style.cssText = "cursor:pointer;font-size:0.75rem;opacity:0.7;";
      sum.textContent = "Thinking";
      const body = document.createElement("div");
      body.className = "llm-md";
      body.style.cssText = "padding:0.25rem 0 0 0.5rem;opacity:0.8;font-size:0.8125rem;";
      det.append(sum, body);
      work.appendChild(det);
      this._thoughtBody = body;
    }
    this._thoughtRawText += delta;
    this._thoughtBody.textContent = this._thoughtRawText;
    if (this._renderMarkdownUrl && !this._thoughtTimer) {
      this._thoughtTimer = setTimeout(async () => {
        this._thoughtTimer = null;
        if (!this._thoughtBody || !this._thoughtRawText) return;
        try {
          const res = await fetch(this._renderMarkdownUrl, {
            method: "POST",
            credentials: "same-origin",
            headers: { "Content-Type": "text/plain; charset=utf-8" },
            body: this._thoughtRawText,
          });
          if (res.ok && this._thoughtBody) {
            this._thoughtBody.innerHTML = await res.text();
          }
        } catch (_) {}
      }, 200);
    }
  }

  formatPayload(val) {
    if (val === undefined || val === null) return "";
    if (typeof val === "string") {
      try {
        return JSON.stringify(JSON.parse(val), null, 2);
      } catch (_) {
        return val;
      }
    }
    try {
      return JSON.stringify(val, null, 2);
    } catch (_) {
      return String(val);
    }
  }

  appendToolEntry(summaryText, id, rawPayload, html) {
    const work = this.ensureWorkGroup();
    if (!work) return;
    const det = document.createElement("details");
    const sum = document.createElement("summary");
    sum.style.cssText = "cursor:pointer;font-size:0.75rem;opacity:0.75;";
    sum.textContent = summaryText;
    const body = document.createElement("div");
    body.style.cssText = "padding:0.25rem 0 0 0.5rem;display:flex;flex-direction:column;gap:0.25rem;";
    if (id) {
      const idEl = document.createElement("div");
      idEl.style.cssText = "font-size:0.7rem;opacity:0.65;";
      idEl.innerHTML = "ID ";
      const code = document.createElement("code");
      code.textContent = id;
      idEl.appendChild(code);
      body.appendChild(idEl);
    }
    if (typeof html === "string" && html !== "") {
      const custom = document.createElement("div");
      body.appendChild(custom);
      fragmentFromResponse(200, html).then(({ nodes }) => {
        custom.replaceChildren(...nodes);
      });
    } else {
      const payloadStr = this.formatPayload(rawPayload);
      if (payloadStr) {
        const pre = document.createElement("pre");
        pre.style.cssText = "white-space:pre-wrap;word-break:break-word;margin:0;padding:0.375rem;border-radius:0.25rem;border:1px solid var(--lariv-base-300, #e5e7eb);font-size:0.75rem;overflow-x:auto;";
        pre.textContent = payloadStr;
        body.appendChild(pre);
      }
    }
    det.append(sum, body);
    work.appendChild(det);
  }

  appendToolCall(p) {
    this._thoughtBody = null;
    this._thoughtRawText = "";
    const label = p.name ? `Function call: ${p.name}` : "Function call";
    this.appendToolEntry(label, p.id, p.arguments, p.html);
  }

  appendToolResult(p) {
    const label = p.name ? `Function response: ${p.name}` : "Function response";
    this.appendToolEntry(label, p.id, p.result, p.html);
  }

  renderHITL(p) {
    const container = this.ensureWorkGroup() || this._hitlArea;
    if (!container) return;
    const box = document.createElement("div");
    box.setAttribute("data-hitl-card", p.id || "");
    box.style.cssText = "border-radius:0.375rem;border:1px solid color-mix(in srgb, var(--lariv-warning, #f59e0b) 50%, transparent);background:color-mix(in srgb, var(--lariv-warning, #f59e0b) 10%, transparent);padding:0.5rem;display:flex;flex-direction:column;gap:0.5rem;";
    const title = document.createElement("div");
    title.style.cssText = "font-size:0.8125rem;font-weight:600;";
    title.textContent = "Approval required: ";
    const code = document.createElement("code");
    code.textContent = p.binding_name || "";
    title.appendChild(code);
    const pre = document.createElement("pre");
    pre.style.cssText = "white-space:pre-wrap;word-break:break-word;margin:0;padding:0.375rem;border-radius:0.25rem;border:1px solid var(--lariv-base-300, #e5e7eb);font-size:0.75rem;overflow-x:auto;";
    pre.textContent = this.formatPayload(p.args);
    const actions = document.createElement("div");
    actions.style.cssText = "display:flex;gap:0.5rem;";
    const approve = document.createElement("button");
    approve.type = "button";
    approve.textContent = "Run";
    approve.style.cssText = "height:1.75rem;padding:0 0.75rem;border:none;border-radius:0.25rem;background:var(--lariv-primary, #422ad5);color:var(--lariv-primary-content, #fff);font:inherit;font-size:0.75rem;font-weight:600;cursor:pointer;";
    approve.addEventListener("click", () => {
      this._ws.send(JSON.stringify({ session_id: this._sessionId, hitl_id: p.id, hitl_approve: true }));
    });
    const deny = document.createElement("button");
    deny.type = "button";
    deny.textContent = "Deny";
    deny.style.cssText = "height:1.75rem;padding:0 0.75rem;border:1px solid var(--lariv-base-300, #e5e7eb);border-radius:0.25rem;background:transparent;color:inherit;font:inherit;font-size:0.75rem;font-weight:600;cursor:pointer;";
    deny.addEventListener("click", () => {
      this._ws.send(JSON.stringify({ session_id: this._sessionId, hitl_id: p.id, hitl_deny: true }));
    });
    actions.append(approve, deny);
    box.append(title, pre, actions);
    container.appendChild(box);
  }

  resolveHITL(p) {
    const id = p.id || "";
    const card = id ? this.querySelector(`[data-hitl-card="${id}"]`) : null;
    if (!card) {
      if (this._hitlArea) this._hitlArea.innerHTML = "";
      return;
    }
    const status = p.approved ? "ran" : "denied";
    card.style.cssText = "border-radius:0.375rem;border:1px solid var(--lariv-base-300, #e5e7eb);padding:0.5rem;font-size:0.8125rem;";
    card.innerHTML = "";
    const code = document.createElement("code");
    code.textContent = p.binding_name || "";
    card.append(code, document.createTextNode(` — ${status}`));
  }

  async uploadFiles() {
    if (!this._fileInput || !this._fileInput.files.length || !this._uploadUrl) return;
    for (const f of this._fileInput.files) {
      const fd = new FormData();
      fd.append("file", f);
      fd.append("session_id", String(this._sessionId));
      const res = await fetch(this._uploadUrl, { method: "POST", body: fd });
      if (res.ok) {
        const info = await res.json();
        this._pendingFiles.push(info);
      }
    }
    this._fileInput.value = "";
    this.#renderPendingFiles();
  }

  #renderPendingFiles() {
    if (!this._attachDiv) return;
    this._attachDiv.innerHTML = "";
    for (const f of this._pendingFiles) {
      const chip = document.createElement("span");
      chip.style.cssText = "padding:0.125rem 0.5rem;border-radius:9999px;border:1px solid var(--lariv-base-300, #e5e7eb);opacity:0.85;";
      chip.textContent = f.name;
      this._attachDiv.appendChild(chip);
    }
  }

  sendMessage() {
    if (!this._ws || this._ws.readyState !== WebSocket.OPEN) return;
    const text = (this._input?.value || "").trim();
    const files = this._pendingFiles.map((f) => f.id);
    if (!text && !files.length) return;

    if (this._transcript && (text || this._pendingFiles.length)) {
      const u = document.createElement("div");
      u.setAttribute("data-role", "user");
      u.style.cssText = "padding:0.5rem 0.75rem;border-radius:0.5rem;font-size:0.875rem;line-height:1.45;background:color-mix(in srgb, var(--lariv-base-content, #18181b) 8%, transparent);white-space:pre-wrap;";
      if (text) {
        const t = document.createElement("div");
        t.textContent = text;
        u.appendChild(t);
      }
      if (this._pendingFiles.length) {
        const chips = document.createElement("div");
        chips.style.cssText = "display:flex;flex-wrap:wrap;gap:0.25rem;font-size:0.75rem;" + (text ? "margin-top:0.375rem;" : "");
        for (const f of this._pendingFiles) {
          const chip = document.createElement("span");
          chip.style.cssText = "padding:0.125rem 0.5rem;border-radius:9999px;border:1px solid var(--lariv-base-300, #e5e7eb);opacity:0.85;";
          chip.textContent = f.name;
          chips.appendChild(chip);
        }
        u.appendChild(chips);
      }
      const anchor = this._liveArea || null;
      this._transcript.insertBefore(u, anchor);
    }

    this._ws.send(JSON.stringify({
      session_id: this._sessionId,
      message: text,
      files,
    }));
    if (this._input) this._input.value = "";
    this._pendingFiles = [];
    if (this._attachDiv) this._attachDiv.textContent = "";
    this.setRunning(true);
  }

  stopTurn() {
    if (!this._ws || this._ws.readyState !== WebSocket.OPEN) return;
    this._ws.send(JSON.stringify({ session_id: this._sessionId, stop: true }));
  }
}

if (!customElements.get("lariv-llm-chat")) {
  customElements.define("lariv-llm-chat", LarivLLMChat);
}
