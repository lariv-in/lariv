import { fragmentFromResponse } from "./lariv-runtime.js";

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

class LarivChat extends HTMLElement {
  static observedAttributes = ["ws-url"];

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
    this._pendingFiles = [];
    this._ws = null;
    this._reconnectTimer = null;
    this._liveBox = null;
    this._liveBody = null;
    this._workDetails = null;
    this._workBody = null;
    this._thoughtBody = null;
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount === 0) {
      this.#renderShadow();
      this.#bindEvents();
      this.#hydrateHistory();
    }
    this.#syncActionVisibility();
    this.connectWS();
  }

  #hydrateHistory() {
    const tpl = this.querySelector("template[data-history]");
    if (!tpl) return;
    const frag = tpl.content.cloneNode(true);
    this._transcript.insertBefore(frag, this._liveArea);
    tpl.remove();
    this.#scrollToBottom();
  }

  disconnectedCallback() {
    this.#closeWS();
  }

  attributeChangedCallback(name, oldVal, newVal) {
    if (name === "ws-url" && oldVal !== newVal && this.isConnected) {
      this.#closeWS();
      this.connectWS();
    }
  }

  get state() {
    return this.getAttribute("state") || "idle";
  }

  setState(next) {
    if (this.getAttribute("state") === next) {
      this.#syncActionVisibility();
      return;
    }
    this.setAttribute("state", next);
    this.#syncActionVisibility();
    this.dispatchEvent(new CustomEvent("lariv-chat-state", { detail: { state: next }, bubbles: true }));
  }

  #renderShadow() {
    this.shadowRoot.innerHTML = `<style>
:host {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  overflow: hidden;
  font-family: Satoshi, sans-serif;
  color: var(--lariv-base-content, #18181b);
  background: var(--lariv-base-100, #fff);
}
:host-context([data-theme="dark"]) {
  color: var(--lariv-base-content, #a6adbb);
  background: var(--lariv-base-100, #1d232a);
}
[hidden] { display: none !important; }
[part="header"] {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  padding: 0.5rem 0.75rem;
  border-bottom: 1px solid var(--lariv-base-300, #e5e7eb);
}
:host-context([data-theme="dark"]) [part="header"] {
  border-bottom-color: var(--lariv-base-300, #15191e);
}
[part="title"] {
  font-size: 0.875rem;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
}
[part="chat-actions"] {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  flex: none;
}
[part="transcript"] {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 0.5rem 0.75rem;
  display: flex;
  flex-direction: column;
  gap: 0.375rem;
}
[part="live-area"] {
  display: flex;
  flex-direction: column;
  gap: 0.625rem;
}
[part="hitl-area"] {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}
[part="composer"] {
  flex: none;
  padding: 0.625rem 0.75rem;
  border-top: 1px solid var(--lariv-base-300, #e5e7eb);
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  background: var(--lariv-base-100, #fff);
}
:host-context([data-theme="dark"]) [part="composer"] {
  border-top-color: var(--lariv-base-300, #15191e);
  background: var(--lariv-base-100, #1d232a);
}
[part="status"] {
  font-size: 0.75rem;
  opacity: 0.7;
}
[part="status"]:empty {
  display: none;
}
[part="input"] {
  width: 100%;
  box-sizing: border-box;
  padding: 0.5rem 0.625rem;
  border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent);
  border-radius: 0.375rem;
  background: var(--lariv-base-100, #fff);
  color: inherit;
  font: inherit;
  font-size: 0.875rem;
  resize: vertical;
}
:host-context([data-theme="dark"]) [part="input"] {
  background: var(--lariv-base-100, #1d232a);
  border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent);
}
[part="attachments"] {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem;
  font-size: 0.75rem;
}
[part="attachments"]:empty { display: none; }
[part="message-actions"] {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  flex-wrap: wrap;
}
.msg-user {
  padding: 0.5rem 0.75rem;
  border-radius: 0.5rem;
  font-size: 0.875rem;
  line-height: 1.45;
  background: color-mix(in srgb, var(--lariv-base-content, #18181b) 8%, transparent);
  white-space: pre-wrap;
}
.msg-assistant {
  padding: 0.25rem 0;
  font-size: 0.875rem;
  line-height: 1.5;
}
.chip {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  font-size: 0.75rem;
  padding: 0.125rem 0.5rem;
  border-radius: 9999px;
  border: 1px solid var(--lariv-base-300, #e5e7eb);
  opacity: 0.85;
}
.chip-remove {
  border: none;
  background: transparent;
  color: inherit;
  cursor: pointer;
  padding: 0;
  font: inherit;
  line-height: 1;
  opacity: 0.7;
}
.chip-remove:hover { opacity: 1; }
.llm-md { min-width: 0; overflow-wrap: anywhere; }
.llm-md > :first-child { margin-top: 0; }
.llm-md > :last-child { margin-bottom: 0; }
.llm-md p { margin: 0.375rem 0; }
.llm-md ul, .llm-md ol { margin: 0.375rem 0; padding-left: 1.25rem; }
.llm-md li { margin: 0.125rem 0; }
.llm-md h1, .llm-md h2, .llm-md h3, .llm-md h4 { margin: 0.5rem 0 0.25rem; font-size: 0.95em; font-weight: 600; }
.llm-md pre {
  white-space: pre-wrap;
  word-break: break-word;
  overflow-x: auto;
  max-width: 100%;
  margin: 0.375rem 0;
  padding: 0.5rem;
  border-radius: 0.375rem;
  border: 1px solid var(--lariv-base-300, #e5e7eb);
  font-size: 0.8125rem;
  box-sizing: border-box;
}
.llm-md pre code { white-space: inherit; word-break: inherit; }
.llm-md code { overflow-wrap: anywhere; }
.llm-md table { display: block; max-width: 100%; overflow-x: auto; border-collapse: collapse; margin: 0.375rem 0; box-sizing: border-box; }
.llm-md th, .llm-md td { white-space: nowrap; }
</style>
<div part="header" hidden>
  <div part="title"><slot name="title"></slot></div>
  <div part="chat-actions"><slot name="chat-actions"></slot></div>
</div>
<div part="transcript">
  <div part="live-area"></div>
  <div part="hitl-area"></div>
</div>
<div part="composer">
  <slot name="context"></slot>
  <div part="status"></div>
  <textarea part="input" rows="3" placeholder="Ask the assistant..."></textarea>
  <div part="attachments"></div>
  <div part="message-actions"><slot name="message-actions"></slot></div>
</div>`;

    this._header = this.shadowRoot.querySelector('[part="header"]');
    this._titleSlot = this.shadowRoot.querySelector('slot[name="title"]');
    this._chatActionsSlot = this.shadowRoot.querySelector('slot[name="chat-actions"]');
    this._messageActionsSlot = this.shadowRoot.querySelector('slot[name="message-actions"]');
    this._transcript = this.shadowRoot.querySelector('[part="transcript"]');
    this._liveArea = this.shadowRoot.querySelector('[part="live-area"]');
    this._hitlArea = this.shadowRoot.querySelector('[part="hitl-area"]');
    this._statusDiv = this.shadowRoot.querySelector('[part="status"]');
    this._input = this.shadowRoot.querySelector('[part="input"]');
    this._attachDiv = this.shadowRoot.querySelector('[part="attachments"]');
  }

  #bindEvents() {
    const updateHeader = () => {
      const hasTitle = this._titleSlot.assignedNodes({ flatten: true }).length > 0;
      const hasActions = this._chatActionsSlot.assignedNodes({ flatten: true }).length > 0;
      this._header.hidden = !hasTitle && !hasActions;
    };
    this._titleSlot.addEventListener("slotchange", updateHeader);
    this._chatActionsSlot.addEventListener("slotchange", updateHeader);
    this._messageActionsSlot.addEventListener("slotchange", () => this.#syncActionVisibility());
    updateHeader();

    this._input.addEventListener("keydown", (e) => {
      if (e.key === "Enter" && !e.shiftKey) {
        e.preventDefault();
        this.send();
      }
    });

    this.addEventListener("click", (e) => {
      const actionEl = e.target?.closest?.("[data-chat-action]");
      if (!actionEl || !this.contains(actionEl)) return;
      const action = actionEl.getAttribute("data-chat-action");
      if (action === "send") {
        e.preventDefault();
        this.send();
      } else if (action === "stop") {
        e.preventDefault();
        this.stop();
      } else if (action === "toggle") {
        e.preventDefault();
        if (this.state === "running") {
          this.stop();
        } else {
          this.send();
        }
      } else if (action === "clear-attachments") {
        e.preventDefault();
        this.clearAttachments();
      }
    });
  }

  #syncActionVisibility() {
    const running = this.state === "running";
    for (const el of this.querySelectorAll("[data-chat-when]")) {
      const when = el.getAttribute("data-chat-when");
      if (when === "running") {
        el.hidden = !running;
      } else if (when === "idle") {
        el.hidden = running;
        if ("disabled" in el) el.disabled = running;
      }
    }
    for (const el of this.querySelectorAll('[data-chat-action="toggle"]')) {
      el.setAttribute("data-state", this.state);
      const icon = el.querySelector("lariv-icon");
      const label = el.querySelector("span");
      const nextIcon = running
        ? (el.getAttribute("data-running-icon") || "player-stop")
        : (el.getAttribute("data-idle-icon") || "send");
      const nextLabel = running
        ? (el.getAttribute("data-running-label") || "Cancel")
        : (el.getAttribute("data-idle-label") || "Send");
      if (icon) icon.setAttribute("name", nextIcon);
      if (label) label.textContent = nextLabel;
      el.setAttribute("aria-label", nextLabel);
    }
  }

  #closeWS() {
    if (this._reconnectTimer) {
      clearTimeout(this._reconnectTimer);
      this._reconnectTimer = null;
    }
    if (this._ws) {
      const ws = this._ws;
      this._ws = null;
      ws.close();
    }
  }

  connectWS() {
    const wsAttr = this.getAttribute("ws-url") || "";
    if (!wsAttr) return;
    if (this._ws) return;

    const initialRunning = this.state === "running";
    if (!initialRunning) {
      this.setState("connecting");
    }
    const url = wsAttr.startsWith("ws://") || wsAttr.startsWith("wss://")
      ? wsAttr
      : `${location.protocol === "https:" ? "wss:" : "ws:"}//${location.host}${wsAttr}`;

    const ws = new WebSocket(url);
    this._ws = ws;

    ws.addEventListener("open", () => {
      if (this._ws !== ws) return;
      if (this.state !== "running") {
        this.setState("idle");
      }
    });

    ws.addEventListener("message", (ev) => {
      if (this._ws !== ws) return;
      try {
        const msg = JSON.parse(ev.data);
        this.handleEvent(msg);
      } catch (_) {}
    });

    ws.addEventListener("close", () => {
      if (this._ws !== ws) return;
      this._ws = null;
      this.setState("disconnected");
      this._reconnectTimer = setTimeout(() => {
        this._reconnectTimer = null;
        if (this.isConnected) this.connectWS();
      }, 2000);
    });
  }

  handleEvent(msg) {
    if (!msg || typeof msg !== "object") return;
    switch (msg.type) {
      case "context_usage":
        if (msg.context_usage) this.updateContextUsage(msg.context_usage);
        break;
      case "status":
        this.setStatus(msg.status || "");
        break;
      case "text":
        if (msg.partial) {
          this.setState("running");
          this.collapseWorkGroup();
          this.#renderLiveText(msg.html || "", msg.text || "");
        } else {
          this.collapseWorkGroup();
          this.#renderLiveText(msg.html || "", msg.text || "");
          this.commitLiveToTranscript();
        }
        break;
      case "thought":
        this.setState("running");
        if (msg.partial) this.setStatus("Thinking...");
        this.#renderThought(msg.html || "", msg.text || "");
        break;
      case "tool_call":
        this.setState("running");
        if (msg.tool_call) {
          this.setStatus(`Running ${msg.tool_call.name || "tool"}...`);
          this.appendToolCall(msg.tool_call);
        }
        break;
      case "tool_result":
        this.setStatus("");
        if (msg.tool_result) {
          this.appendToolResult(msg.tool_result);
        }
        break;
      case "hitl_request":
        this.setState("running");
        if (msg.hitl_request) this.renderHITL(msg.hitl_request);
        break;
      case "hitl_resolved":
        if (msg.hitl_resolved) this.resolveHITL(msg.hitl_resolved);
        break;
      case "turn_done":
        this.setState("idle");
        this.setStatus("");
        this.collapseWorkGroup();
        this.commitLiveToTranscript();
        break;
      case "error":
        this.setState("idle");
        this.setStatus(msg.error || "Error");
        break;
    }
    this.#scrollToBottom();
  }

  #appendUserBubble(text, files) {
    const u = document.createElement("div");
    u.className = "msg-user";
    u.setAttribute("data-role", "user");
    if (text) {
      const t = document.createElement("div");
      t.textContent = text;
      u.appendChild(t);
    }
    if (files && files.length) {
      const chips = document.createElement("div");
      chips.style.cssText = "display:flex;flex-wrap:wrap;gap:0.25rem;" + (text ? "margin-top:0.375rem;" : "");
      for (const name of files) {
        const chip = document.createElement("span");
        chip.className = "chip";
        chip.textContent = typeof name === "string" ? name : name?.name || "";
        chips.appendChild(chip);
      }
      u.appendChild(chips);
    }
    this._transcript.insertBefore(u, this._liveArea);
  }

  setStatus(text) {
    if (this._statusDiv) {
      this._statusDiv.textContent = text;
    }
  }

  updateContextUsage(u) {
    if (!u || typeof u.percent !== "number") return;
    this.dispatchEvent(new CustomEvent("lariv-chat-context", { detail: u, bubbles: true }));
  }

  #renderLiveText(html, text) {
    if (!this._liveBox) {
      this._liveBox = document.createElement("div");
      this._liveBox.className = "msg-assistant";
      this._liveBox.setAttribute("data-role", "assistant");
      this._liveBody = document.createElement("div");
      this._liveBody.className = "llm-md";
      this._liveBox.appendChild(this._liveBody);
      this._liveArea.appendChild(this._liveBox);
    }
    if (html) {
      this._liveBody.innerHTML = html;
    } else if (text) {
      this._liveBody.textContent = text;
    }
  }

  commitLiveToTranscript() {
    if (this._liveBox && this._transcript) {
      this._transcript.insertBefore(this._liveBox, this._liveArea);
      this._liveBox = null;
      this._liveBody = null;
    }
    this._workDetails = null;
    this._workBody = null;
    this._thoughtBody = null;
  }

  ensureWorkGroup() {
    if (this._workBody) return this._workBody;
    const details = document.createElement("details");
    details.open = true;
    details.style.cssText = "font-size:0.8125rem;margin-bottom:0.25rem;";
    const summary = document.createElement("summary");
    summary.style.cssText = "cursor:pointer;font-size:0.75rem;opacity:0.7;";
    summary.textContent = "Work";
    const body = document.createElement("div");
    body.style.cssText = "padding:0.375rem 0 0 0.5rem;display:flex;flex-direction:column;gap:0.375rem;border-left:2px solid var(--lariv-base-300, #e5e7eb);";
    details.append(summary, body);
    this._transcript.insertBefore(details, this._liveArea);
    this._workDetails = details;
    this._workBody = body;
    return body;
  }

  collapseWorkGroup() {
    if (this._workDetails) {
      this._workDetails.open = false;
    }
  }

  #renderThought(html, text) {
    if (!html && !text) return;
    const work = this.ensureWorkGroup();
    if (!this._thoughtBody) {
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
    if (html) {
      this._thoughtBody.innerHTML = html;
    } else {
      this._thoughtBody.textContent = text;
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

  #buildToolEntry(summaryText, id, rawPayload, html) {
    const det = document.createElement("details");
    const sum = document.createElement("summary");
    sum.style.cssText = "cursor:pointer;font-size:0.75rem;opacity:0.75;";
    sum.textContent = summaryText;
    const body = document.createElement("div");
    body.style.cssText = "padding:0.25rem 0 0 0.5rem;display:flex;flex-direction:column;gap:0.25rem;";
    if (id) {
      const idEl = document.createElement("div");
      idEl.style.cssText = "font-size:0.7rem;opacity:0.65;";
      idEl.textContent = "ID ";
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
    return det;
  }

  appendToolCall(tc) {
    this._thoughtBody = null;
    const work = this.ensureWorkGroup();
    const label = tc.name ? `Function call: ${tc.name}` : "Function call";
    work.appendChild(this.#buildToolEntry(label, tc.id, tc.arguments, tc.html));
  }

  appendToolResult(tr) {
    const work = this.ensureWorkGroup();
    const label = tr.name ? `Function response: ${tr.name}` : "Function response";
    work.appendChild(this.#buildToolEntry(label, tr.id, tr.result, tr.html));
  }

  renderHITL(p) {
    if (p.id && this.shadowRoot.querySelector(`[data-hitl-card="${CSS.escape(p.id)}"]`)) {
      return;
    }
    const container = this.ensureWorkGroup() || this._hitlArea;
    const box = document.createElement("div");
    box.setAttribute("data-hitl-card", p.id || "");
    box.style.cssText = "border-radius:0.375rem;border:1px solid color-mix(in srgb, var(--lariv-warning, #f59e0b) 50%, transparent);background:color-mix(in srgb, var(--lariv-warning, #f59e0b) 10%, transparent);padding:0.5rem;display:flex;flex-direction:column;gap:0.5rem;";
    const header = document.createElement("div");
    header.style.cssText = "display:flex;align-items:center;justify-content:space-between;gap:0.5rem;";
    const title = document.createElement("div");
    title.style.cssText = "font-size:0.8125rem;font-weight:600;";
    title.textContent = "Approval required: ";
    const code = document.createElement("code");
    code.textContent = p.binding_name || "";
    title.appendChild(code);
    header.appendChild(title);

    const hasHTML = typeof p.html === "string" && p.html !== "";
    const pre = document.createElement("pre");
    pre.setAttribute("data-hitl-raw", "");
    pre.style.cssText = "white-space:pre-wrap;word-break:break-word;margin:0;padding:0.375rem;border-radius:0.25rem;border:1px solid var(--lariv-base-300, #e5e7eb);font-size:0.75rem;overflow-x:auto;";
    pre.textContent = this.formatPayload(p.args);

    const bodyNodes = [];
    if (hasHTML) {
      const htmlBox = document.createElement("div");
      htmlBox.setAttribute("data-hitl-html", "");
      htmlBox.style.cssText = "padding:0.375rem;border-radius:0.25rem;border:1px solid var(--lariv-base-300, #e5e7eb);font-size:0.75rem;background:var(--lariv-base-100, #fff);";
      fragmentFromResponse(200, p.html).then(({ nodes }) => {
        htmlBox.replaceChildren(...nodes);
      });
      pre.hidden = true;

      const toggle = document.createElement("button");
      toggle.type = "button";
      toggle.setAttribute("data-hitl-toggle", "");
      toggle.textContent = "Raw JSON";
      toggle.style.cssText = "height:1.5rem;padding:0 0.5rem;border:1px solid var(--lariv-base-300, #e5e7eb);border-radius:0.25rem;background:transparent;color:inherit;font:inherit;font-size:0.6875rem;font-weight:500;cursor:pointer;flex:none;";
      toggle.addEventListener("click", () => {
        const showingRaw = !pre.hidden;
        pre.hidden = showingRaw;
        htmlBox.hidden = !showingRaw;
        toggle.textContent = showingRaw ? "Raw JSON" : "Formatted";
      });
      header.appendChild(toggle);
      bodyNodes.push(htmlBox, pre);
    } else {
      bodyNodes.push(pre);
    }

    const actions = document.createElement("div");
    actions.style.cssText = "display:flex;gap:0.5rem;";
    const approve = document.createElement("button");
    approve.type = "button";
    approve.textContent = "Run";
    approve.style.cssText = "height:1.75rem;padding:0 0.75rem;border:none;border-radius:0.25rem;background:var(--lariv-primary, #422ad5);color:var(--lariv-primary-content, #fff);font:inherit;font-size:0.75rem;font-weight:600;cursor:pointer;";
    approve.addEventListener("click", () => {
      if (this._ws && this._ws.readyState === WebSocket.OPEN) {
        this._ws.send(JSON.stringify({ hitl_id: p.id, hitl_approve: true }));
      }
    });
    const deny = document.createElement("button");
    deny.type = "button";
    deny.textContent = "Deny";
    deny.style.cssText = "height:1.75rem;padding:0 0.75rem;border:1px solid var(--lariv-base-300, #e5e7eb);border-radius:0.25rem;background:transparent;color:inherit;font:inherit;font-size:0.75rem;font-weight:600;cursor:pointer;";
    deny.addEventListener("click", () => {
      if (this._ws && this._ws.readyState === WebSocket.OPEN) {
        this._ws.send(JSON.stringify({ hitl_id: p.id, hitl_deny: true }));
      }
    });
    actions.append(approve, deny);
    box.append(header, ...bodyNodes, actions);
    container.appendChild(box);
  }

  resolveHITL(p) {
    const id = p.id || "";
    const card = id ? this.shadowRoot.querySelector(`[data-hitl-card="${CSS.escape(id)}"]`) : null;
    if (!card) {
      if (this._hitlArea) this._hitlArea.innerHTML = "";
      return;
    }

    const name = p.binding_name || "";
    let stateLabel = "denied";
    if (p.approved) {
      if (p.pending) {
        stateLabel = "running";
      } else if (p.error) {
        stateLabel = "failed";
      } else {
        stateLabel = "ran";
      }
    }

    const det = document.createElement("details");
    const sum = document.createElement("summary");
    sum.style.cssText = "cursor:pointer;font-size:0.75rem;opacity:0.8;";
    sum.textContent = name ? `HITL ${stateLabel}: ${name}` : `HITL ${stateLabel}`;

    const body = document.createElement("div");
    body.style.cssText = "padding:0.375rem 0 0 0.5rem;display:flex;flex-direction:column;gap:0.375rem;font-size:0.75rem;";

    if (id) {
      const idEl = document.createElement("div");
      idEl.style.cssText = "font-size:0.7rem;opacity:0.65;";
      idEl.textContent = "ID ";
      const code = document.createElement("code");
      code.textContent = id;
      idEl.appendChild(code);
      body.appendChild(idEl);
    }

    const argsSection = document.createElement("div");
    argsSection.style.cssText = "display:flex;flex-direction:column;gap:0.25rem;";
    const argsHeader = document.createElement("div");
    argsHeader.style.cssText = "display:flex;align-items:center;justify-content:space-between;gap:0.5rem;";
    const argsLabel = document.createElement("div");
    argsLabel.style.cssText = "font-size:0.7rem;font-weight:600;opacity:0.75;";
    argsLabel.textContent = "Arguments";
    argsHeader.appendChild(argsLabel);

    const hasHTML = typeof p.html === "string" && p.html !== "";
    const argsPre = document.createElement("pre");
    argsPre.style.cssText = "white-space:pre-wrap;word-break:break-word;margin:0;padding:0.375rem;border-radius:0.25rem;border:1px solid var(--lariv-base-300, #e5e7eb);font-size:0.75rem;overflow-x:auto;";
    argsPre.textContent = this.formatPayload(p.args);

    if (hasHTML) {
      const htmlBox = document.createElement("div");
      htmlBox.style.cssText = "padding:0.375rem;border-radius:0.25rem;border:1px solid var(--lariv-base-300, #e5e7eb);font-size:0.75rem;background:var(--lariv-base-100, #fff);";
      fragmentFromResponse(200, p.html).then(({ nodes }) => {
        htmlBox.replaceChildren(...nodes);
      });
      argsPre.hidden = true;
      const toggle = document.createElement("button");
      toggle.type = "button";
      toggle.textContent = "Raw JSON";
      toggle.style.cssText = "height:1.375rem;padding:0 0.5rem;border:1px solid var(--lariv-base-300, #e5e7eb);border-radius:0.25rem;background:transparent;color:inherit;font:inherit;font-size:0.6875rem;font-weight:500;cursor:pointer;flex:none;";
      toggle.addEventListener("click", () => {
        const showingRaw = !argsPre.hidden;
        argsPre.hidden = showingRaw;
        htmlBox.hidden = !showingRaw;
        toggle.textContent = showingRaw ? "Raw JSON" : "Formatted";
      });
      argsHeader.appendChild(toggle);
      argsSection.append(argsHeader, htmlBox, argsPre);
      body.appendChild(argsSection);
    } else if (argsPre.textContent) {
      argsSection.append(argsHeader, argsPre);
      body.appendChild(argsSection);
    }

    if (!p.pending) {
      const respSection = document.createElement("div");
      respSection.style.cssText = "display:flex;flex-direction:column;gap:0.25rem;";
      const respLabel = document.createElement("div");
      respLabel.style.cssText = "font-size:0.7rem;font-weight:600;opacity:0.75;";
      respLabel.textContent = "Response";
      respSection.appendChild(respLabel);

      if (!p.approved || p.error) {
        const errBox = document.createElement("div");
        errBox.style.cssText = "padding:0.375rem 0.5rem;border-radius:0.25rem;border:1px solid color-mix(in srgb, var(--lariv-error, #ef4444) 45%, transparent);background:color-mix(in srgb, var(--lariv-error, #ef4444) 8%, transparent);color:var(--lariv-error, #ef4444);font-size:0.75rem;";
        errBox.textContent = p.error || "action denied by user";
        respSection.appendChild(errBox);
      } else {
        const resStr = this.formatPayload(p.result);
        const resPre = document.createElement("pre");
        resPre.style.cssText = "white-space:pre-wrap;word-break:break-word;margin:0;padding:0.375rem;border-radius:0.25rem;border:1px solid var(--lariv-base-300, #e5e7eb);font-size:0.75rem;overflow-x:auto;";
        resPre.textContent = resStr || "null";
        respSection.appendChild(resPre);
      }
      body.appendChild(respSection);
    }

    det.append(sum, body);
    card.style.cssText = "border-radius:0.375rem;border:1px solid var(--lariv-base-300, #e5e7eb);padding:0.375rem 0.5rem;font-size:0.75rem;";
    card.replaceChildren(det);
  }

  addAttachment(file) {
    if (!file || file.id === undefined || file.id === null) return;
    if (this._pendingFiles.some((f) => f.id === file.id)) return;
    this._pendingFiles.push({ id: file.id, name: file.name || `File #${file.id}` });
    this.#renderPendingFiles();
  }

  removeAttachment(id) {
    this._pendingFiles = this._pendingFiles.filter((f) => f.id !== id);
    this.#renderPendingFiles();
  }

  clearAttachments() {
    this._pendingFiles = [];
    this.#renderPendingFiles();
  }

  #renderPendingFiles() {
    this._attachDiv.innerHTML = "";
    for (const f of this._pendingFiles) {
      const chip = document.createElement("span");
      chip.className = "chip";
      const label = document.createElement("span");
      label.textContent = f.name;
      const removeBtn = document.createElement("button");
      removeBtn.type = "button";
      removeBtn.className = "chip-remove";
      removeBtn.setAttribute("aria-label", `Remove ${f.name}`);
      removeBtn.textContent = "×";
      removeBtn.addEventListener("click", () => this.removeAttachment(f.id));
      chip.append(label, removeBtn);
      this._attachDiv.appendChild(chip);
    }
  }

  send() {
    if (!this._ws || this._ws.readyState !== WebSocket.OPEN) return;
    const text = (this._input?.value || "").trim();
    const files = this._pendingFiles.map((f) => f.id);
    if (!text && !files.length) return;

    this.#appendUserBubble(text, this._pendingFiles.map((f) => f.name));
    this._ws.send(JSON.stringify({ message: text, files }));
    this._input.value = "";
    this.clearAttachments();
    this.setState("running");
    this.#scrollToBottom();
  }

  stop() {
    if (!this._ws || this._ws.readyState !== WebSocket.OPEN) return;
    this._ws.send(JSON.stringify({ stop: true }));
  }

  #scrollToBottom() {
    if (!this._transcript) return;
    requestAnimationFrame(() => {
      this._transcript.scrollTop = this._transcript.scrollHeight;
    });
  }
}

if (!customElements.get("lariv-chat")) {
  customElements.define("lariv-chat", LarivChat);
}
