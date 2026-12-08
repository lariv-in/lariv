import { editorViewCtx, remarkCtx } from "@milkdown/kit/core";
import {
  headingAttr,
  headingIdGenerator,
  headingSchema,
  paragraphAttr,
  paragraphSchema,
} from "@milkdown/kit/preset/commonmark";
import { $command, $remark } from "@milkdown/kit/utils";

const VALID_ALIGNMENTS = new Set(["left", "center", "right", "justify"]);
const ALIGNED_HTML_RE =
  /^\s*<(p|h[1-6])\s+style=["']text-align:\s*(left|center|right|justify)\s*;?["']\s*>([\s\S]*)<\/\1>\s*$/i;

function readDOMTextAlign(dom) {
  if (!(dom instanceof HTMLElement)) return null;
  const align = (dom.style?.textAlign || "").trim().toLowerCase();
  return VALID_ALIGNMENTS.has(align) ? align : null;
}

function validateTextAlign(v) {
  if (v !== null && !VALID_ALIGNMENTS.has(v)) {
    throw new RangeError(`Invalid textAlign: ${v}`);
  }
}

function mergeTextAlignStyle(attrs, textAlign) {
  if (!textAlign) return attrs;
  return {
    ...attrs,
    style: attrs.style ? `${attrs.style}; text-align: ${textAlign}` : `text-align: ${textAlign}`,
  };
}

function serializeAlignedHTML(ctx, state, node, tag) {
  const temp = new state.constructor(state.schema);
  temp.openNode("root");
  temp.openNode("paragraph");
  temp.next(node.content);
  temp.closeNode();
  const inner = temp.toString(ctx.get(remarkCtx)).trim();
  state.addNode("html", undefined, `<${tag} style="text-align: ${node.attrs.textAlign}">${inner}</${tag}>`);
}

function transformAlignedHTMLTree(tree, remark) {
  if (!tree || !Array.isArray(tree.children)) return;
  for (let i = 0; i < tree.children.length; i++) {
    const child = tree.children[i];
    let rawHTML = null;
    if (child.type === "html" && typeof child.value === "string") {
      rawHTML = child.value;
    } else if (
      child.type === "paragraph" &&
      Array.isArray(child.children) &&
      child.children.length === 1 &&
      child.children[0].type === "html" &&
      typeof child.children[0].value === "string"
    ) {
      rawHTML = child.children[0].value;
    }

    if (rawHTML !== null) {
      const m = ALIGNED_HTML_RE.exec(rawHTML);
      if (m) {
        const tag = m[1].toLowerCase();
        const align = m[2].toLowerCase();
        const inner = m[3];
        const parsed = remark.parse(inner);
        let inlineChildren = [];
        if (Array.isArray(parsed.children) && parsed.children.length > 0) {
          const first = parsed.children[0];
          inlineChildren = Array.isArray(first.children) ? first.children : [];
        }
        if (tag === "p") {
          tree.children[i] = {
            type: "paragraph",
            data: { textAlign: align },
            children: inlineChildren,
          };
        } else {
          tree.children[i] = {
            type: "heading",
            depth: Number(tag.slice(1)),
            data: { textAlign: align },
            children: inlineChildren,
          };
        }
        continue;
      }
    }

    transformAlignedHTMLTree(child, remark);
  }
}

export const remarkTextAlign = $remark("remarkTextAlign", (ctx) => () => (tree) => {
  transformAlignedHTMLTree(tree, ctx.get(remarkCtx));
});

export const alignedParagraphSchema = paragraphSchema.extendSchema((prev) => (ctx) => {
  const base = prev(ctx);
  return {
    ...base,
    attrs: {
      ...base.attrs,
      textAlign: { default: null, validate: validateTextAlign },
    },
    parseDOM: [
      {
        tag: "p",
        getAttrs: (dom) => ({ textAlign: readDOMTextAlign(dom) }),
      },
    ],
    toDOM: (node) => ["p", mergeTextAlignStyle(ctx.get(paragraphAttr.key)(node), node.attrs.textAlign), 0],
    parseMarkdown: {
      match: (node) => node.type === "paragraph",
      runner: (state, node, type) => {
        const textAlign = node.data?.textAlign ?? null;
        state.openNode(type, textAlign ? { textAlign } : undefined);
        if (node.children) state.next(node.children);
        else state.addText(node.value || "");
        state.closeNode();
      },
    },
    toMarkdown: {
      match: (node) => node.type.name === "paragraph",
      runner: (state, node) => {
        if (node.attrs.textAlign) {
          serializeAlignedHTML(ctx, state, node, "p");
          return;
        }
        base.toMarkdown.runner(state, node);
      },
    },
  };
});

export const alignedHeadingSchema = headingSchema.extendSchema((prev) => (ctx) => {
  const base = prev(ctx);
  const getId = ctx.get(headingIdGenerator.key);
  return {
    ...base,
    attrs: {
      ...base.attrs,
      textAlign: { default: null, validate: validateTextAlign },
    },
    parseDOM: (base.parseDOM || []).map((rule) => ({
      ...rule,
      getAttrs: (dom) => ({
        ...(typeof rule.getAttrs === "function" ? rule.getAttrs(dom) : {}),
        textAlign: readDOMTextAlign(dom),
      }),
    })),
    toDOM: (node) => [
      `h${node.attrs.level}`,
      mergeTextAlignStyle(
        {
          ...ctx.get(headingAttr.key)(node),
          id: node.attrs.id || getId(node),
        },
        node.attrs.textAlign,
      ),
      0,
    ],
    parseMarkdown: {
      match: ({ type }) => type === "heading",
      runner: (state, node, type) => {
        const textAlign = node.data?.textAlign ?? null;
        state.openNode(type, textAlign ? { level: node.depth, textAlign } : { level: node.depth });
        state.next(node.children);
        state.closeNode();
      },
    },
    toMarkdown: {
      match: (node) => node.type.name === "heading",
      runner: (state, node) => {
        if (node.attrs.textAlign) {
          serializeAlignedHTML(ctx, state, node, `h${node.attrs.level}`);
          return;
        }
        base.toMarkdown.runner(state, node);
      },
    },
  };
});

export const setTextAlignCommand = $command("SetTextAlign", (ctx) => (align) => {
  return (state, dispatch) => {
    const nextValue = VALID_ALIGNMENTS.has(align) ? align : null;
    const pType = paragraphSchema.type(ctx);
    const hType = headingSchema.type(ctx);
    const { from, to } = state.selection;
    const targets = [];
    state.doc.nodesBetween(from, to, (node, pos) => {
      if (node.type === pType || node.type === hType) {
        targets.push({ node, pos });
        return false;
      }
      return true;
    });
    if (targets.length === 0) return false;
    const allMatch = nextValue !== null && targets.every(({ node }) => node.attrs.textAlign === nextValue);
    const targetAlign = allMatch ? null : nextValue;
    if (dispatch) {
      const tr = state.tr;
      for (const { node, pos } of targets) {
        tr.setNodeMarkup(pos, undefined, { ...node.attrs, textAlign: targetAlign });
      }
      dispatch(tr);
    }
    return true;
  };
});

export function isTextAlignActive(ctx, align) {
  const view = ctx.get(editorViewCtx);
  const pType = paragraphSchema.type(ctx);
  const hType = headingSchema.type(ctx);
  const { from, to } = view.state.selection;
  let found = false;
  let allMatch = true;
  view.state.doc.nodesBetween(from, to, (node) => {
    if (node.type === pType || node.type === hType) {
      found = true;
      if (node.attrs.textAlign !== align) allMatch = false;
      return false;
    }
    return true;
  });
  return found && allMatch;
}

export const textAlignPlugins = [
  remarkTextAlign,
  alignedParagraphSchema,
  alignedHeadingSchema,
  setTextAlignCommand,
].flat();
