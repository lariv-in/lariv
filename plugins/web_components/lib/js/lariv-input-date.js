import { LarivInputCalendarBase } from "./lariv-input-calendar-base.js";

class LarivInputDate extends LarivInputCalendarBase {
  static mode = "date";
}

if (!customElements.get("lariv-input-date")) customElements.define("lariv-input-date", LarivInputDate);
