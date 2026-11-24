import { LarivButtonModal } from "./lariv-button-modal.js";

class LarivButtonModalForm extends LarivButtonModal {}

if (!customElements.get("lariv-button-modal-form")) customElements.define("lariv-button-modal-form", LarivButtonModalForm);
