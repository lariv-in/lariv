import { autocompletion } from "@codemirror/autocomplete";
import { LRLanguage, syntaxHighlighting } from "@codemirror/language";
import { linter } from "@codemirror/lint";
import { styleTags, tags } from "@lezer/highlight";
import { filterHighlightStyle } from "../theme.js";
import { registerCodeLanguage } from "./lariv-input-code-textarea.js";
import { parser } from "./lucene/parser.js";

const luceneLanguage = LRLanguage.define({
  parser: parser.configure({
    props: [
      styleTags({
        FieldName: tags.propertyName,
        "And Or Not To Bang Colon CompareOp Star Question": tags.operator,
        String: tags.string,
        Number: tags.number,
      }),
    ],
  }),
});

const boolOptions = [
  { label: "AND", type: "keyword" },
  { label: "OR", type: "keyword" },
  { label: "NOT", type: "keyword" },
];

export function lucene({ schema }) {
  return [
    luceneLanguage,
    syntaxHighlighting(filterHighlightStyle),
    linter((view) => lintLucene(view.state.doc.toString(), schema)),
    autocompletion({
      override: [
        (context) => completeLucene(context.state.doc.toString(), context.pos, schema),
      ],
    }),
  ];
}

export function lintLucene(text, schema) {
  const diagnostics = [];
  const spans = quoteSpans(text);
  const unclosed = unclosedQuote(text);
  if (unclosed >= 0) {
    diagnostics.push({
      from: unclosed,
      to: text.length,
      severity: "error",
      message: "Unclosed quote",
    });
    spans.push([unclosed, text.length]);
  }

  const trimmed = text.trimEnd();
  const trailing = /(?:^|\s)(AND|OR|NOT)$/i.exec(trimmed);
  if (trailing && !covered(spans, trimmed.length - trailing[1].length)) {
    const from = trimmed.length - trailing[1].length;
    diagnostics.push({
      from,
      to: from + trailing[1].length,
      severity: "error",
      message: "Trailing boolean operator",
    });
  }

  const fields = schema?.fields;
  if (Array.isArray(fields) && fields.length > 0) {
    const known = new Set();
    for (const field of fields) {
      if (field && typeof field.name === "string" && field.name !== "") known.add(field.name);
    }
    const re = /([A-Za-z_][\w.]*)\s*(?::|>=|<=|>|<)/g;
    let match;
    while ((match = re.exec(text))) {
      if (covered(spans, match.index) || known.has(match[1])) continue;
      diagnostics.push({
        from: match.index,
        to: match.index + match[1].length,
        severity: "error",
        message: "Unknown field " + match[1],
      });
    }
  }
  return diagnostics;
}

export function completeLucene(text, pos, schema) {
  const before = text.slice(0, pos);
  const fields = Array.isArray(schema?.fields) ? schema.fields : [];
  const value = valueContext(before);
  if (value) {
    const match = fields.find((field) => field && field.name === value.field);
    const values = Array.isArray(match?.values) ? match.values.map((entry) => String(entry)) : [];
    if (values.length === 0) return null;
    return {
      from: value.from,
      options: values.map((entry) => ({
        label: value.quote ? entry : quoteIfNeeded(entry),
        type: "constant",
      })),
      validFor: value.quote ? /^[^"]*$/ : /^[^"\s]*$/,
    };
  }

  const word = /[A-Za-z_][\w.]*$/.exec(before);
  const from = word ? word.index : pos;
  const head = before.slice(0, from);
  if (isFieldPosition(head)) {
    const names = [];
    for (const field of fields) {
      if (field && typeof field.name === "string" && field.name !== "") names.push(field.name);
    }
    if (names.length === 0) return null;
    return {
      from,
      options: names.map((name) => ({ label: name, type: "property" })),
      validFor: /^[A-Za-z_][\w.]*$/,
    };
  }
  if (isBoolPosition(head)) {
    return {
      from,
      options: boolOptions,
      validFor: /^[A-Za-z]*$/,
    };
  }
  return null;
}

function valueContext(before) {
  if (before.endsWith('"') && unclosedQuote(before) < 0) return null;
  const match = /([A-Za-z_][\w.]*)\s*:(\s*(?:>=|<=|>|<))?\s*("?)([^"\s]*)$/.exec(before);
  if (!match) return null;
  return {
    field: match[1],
    quote: match[3] === '"',
    from: before.length - match[4].length,
  };
}

function isFieldPosition(head) {
  if (/^\s*$/.test(head)) return true;
  if (/\(\s*$/.test(head)) return true;
  if (/(?:^|[\s(])(?:AND|OR|NOT)\s+$/i.test(head)) return true;
  if (/(?:^|\s)!\s*$/.test(head)) return true;
  return false;
}

function isBoolPosition(head) {
  if (isFieldPosition(head)) return false;
  if (/:\s*(?:>=|<=|>|<)?\s*$/.test(head)) return false;
  return /\S\s+$/.test(head);
}

function quoteIfNeeded(value) {
  if (!/[\s"]/.test(value)) return value;
  return '"' + value.replace(/\\/g, "\\\\").replace(/"/g, '\\"') + '"';
}

function quoteSpans(text) {
  const spans = [];
  let start = -1;
  for (let i = 0; i < text.length; i++) {
    if (text[i] === "\\") {
      i++;
      continue;
    }
    if (text[i] !== '"') continue;
    if (start < 0) start = i;
    else {
      spans.push([start, i + 1]);
      start = -1;
    }
  }
  return spans;
}

function unclosedQuote(text) {
  let start = -1;
  for (let i = 0; i < text.length; i++) {
    if (text[i] === "\\") {
      i++;
      continue;
    }
    if (text[i] !== '"') continue;
    start = start < 0 ? i : -1;
  }
  return start;
}

function covered(spans, index) {
  for (const [from, to] of spans) {
    if (index >= from && index < to) return true;
  }
  return false;
}

registerCodeLanguage("lucene", lucene);
