import { LarivButtonPost } from "./lariv-button-post.js";

class LarivButtonDelete extends LarivButtonPost {
  static defaultLabel = "Delete";
  static defaultVariant = "error";
  static method = "DELETE";
}

if (!customElements.get("lariv-button-delete")) customElements.define("lariv-button-delete", LarivButtonDelete);
