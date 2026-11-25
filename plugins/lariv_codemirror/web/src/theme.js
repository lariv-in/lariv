import { HighlightStyle } from "@codemirror/language";
import { tags } from "@lezer/highlight";

// Class names are colored in the filter input's shadow stylesheet so every
// language shares one light and dark palette.
export const filterHighlightStyle = HighlightStyle.define([
  { tag: tags.propertyName, class: "cm-field" },
  { tag: tags.operator, class: "cm-operator" },
  { tag: tags.string, class: "cm-string" },
  { tag: tags.number, class: "cm-number" },
]);
