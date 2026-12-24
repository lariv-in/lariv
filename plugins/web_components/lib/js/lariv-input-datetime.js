import { LarivInputCalendarBase } from "./lariv-input-calendar-base.js";

class LarivInputDatetime extends LarivInputCalendarBase {
  static mode = "datetime";
}

if (!customElements.get("lariv-input-datetime")) customElements.define("lariv-input-datetime", LarivInputDatetime);
