import { LarivInputNumber } from "./lariv-input-number.js";

class LarivInputPointsDecimal extends LarivInputNumber {}

if (!customElements.get("lariv-input-points-decimal")) customElements.define("lariv-input-points-decimal", LarivInputPointsDecimal);
