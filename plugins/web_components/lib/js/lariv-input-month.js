import { LarivInputCalendarBase } from "./lariv-input-calendar-base.js";

class LarivInputMonth extends LarivInputCalendarBase {
  static mode = "month";
}

if (!customElements.get("lariv-input-month")) customElements.define("lariv-input-month", LarivInputMonth);
