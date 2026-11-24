import "./lariv-modal.js";
import { LarivButtonPost } from "./lariv-button-post.js";
import "./lariv-button-submit.js";

// Clicking opens a confirmation modal. Its confirm button is a delete button
// marked `confirmed`, which sends the DELETE request directly.
class LarivButtonDelete extends LarivButtonPost {
  static defaultLabel = "Delete";
  static defaultVariant = "error";
  static method = "DELETE";

  onClick() {
    if (this.hasAttribute("confirmed")) {
      super.onClick();
      this.closest("lariv-modal")?.remove();
      return;
    }
    this.confirm();
  }

  confirm() {
    const modal = document.createElement("lariv-modal");

    const message = document.createElement("p");
    message.textContent = this.getAttribute("confirm-message") || "Are you sure you want to delete this? This cannot be undone.";

    const actions = document.createElement("div");
    actions.style.cssText = "display: flex; justify-content: flex-end; gap: 0.5rem; margin-top: 1rem;";

    const cancel = document.createElement("lariv-button-submit");
    cancel.setAttribute("variant", "neutral");
    cancel.setAttribute("fit", "");
    cancel.setAttribute("label", "Cancel");
    cancel.addEventListener("click", () => modal.remove());

    const confirm = document.createElement("lariv-button-delete");
    confirm.setAttribute("confirmed", "");
    confirm.setAttribute("fit", "");
    confirm.setAttribute("label", this.getAttribute("label") || "Delete");
    const action = this.getAttribute("action");
    const href = this.getAttribute("href");
    if (action) confirm.setAttribute("action", action);
    if (href) confirm.setAttribute("href", href);

    actions.append(cancel, confirm);
    modal.append(message, actions);
    document.body.appendChild(modal);
  }
}

if (!customElements.get("lariv-button-delete")) customElements.define("lariv-button-delete", LarivButtonDelete);
