import { LarivInputCalendarBase } from "./lariv-input-calendar-base.js";

class LarivInputTime extends LarivInputCalendarBase {
  static mode = "time";
}

if (!customElements.get("lariv-input-time")) customElements.define("lariv-input-time", LarivInputTime);
