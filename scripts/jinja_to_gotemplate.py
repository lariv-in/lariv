#!/usr/bin/env python3
"""Convert Jinja (minijinja) templates to Go text/template.

The Rust version rendered PDF templates with minijinja. The Go version renders
Go text/template. This tool converts a template ahead of time, either a file or a
row saved in the database, so the Go renderer never has to read Jinja.

Usage:
    jinja_to_gotemplate.py convert FILE...           print converted FILE (or - for stdin)
    jinja_to_gotemplate.py convert -i FILE...        rewrite FILE in place
    jinja_to_gotemplate.py convert --check FILE...   exit 1 if a file is Jinja
    jinja_to_gotemplate.py db [--dry-run]            convert saved template rows via psql

Supported Jinja:
    {{ expr }}   {# comment #}   {%- ... -%} whitespace control
    {% if/elif/else/endif %}   {% for x in seq [if cond] %}...{% else %}...{% endfor %}
    {% set x = expr %}   loop.index / index0 / first / last / length
    expressions: names, a.b, a["k"], a[:n], f(x), x | filter(args), a if c else b, and / or / not,
    == != < > <= >=, in / not in, is [not] defined / none / undefined, + - * ~,
    string / number / true / false / none / [list] literals

Not supported (the tool stops with a line number instead of guessing):
    macros, include, import, extends, block, raw, with,
    method calls such as x.split(","), `for k, v in ...`.

Data is read as `.Name` at the top level and `$.Name` inside a `range`, where the
dot is rebound to the element. The output relies on small `j*` helper functions that the Go renderer
registers (plugins/finance_common/lib/jinja_helpers.go).
"""

from __future__ import annotations

import argparse
import datetime
import json
import os
import re
import subprocess
import sys
from dataclasses import dataclass, field


class ConvertError(Exception):
    pass


# --------------------------------------------------------------------------
# Detecting Jinja
# --------------------------------------------------------------------------

GO_KEYWORDS = {
    "if", "else", "end", "range", "with", "define", "template", "block",
    "break", "continue", "nil", "true", "false",
}

# Functions the Go renderer registers (finance_common PDFFuncs) plus text/template builtins.
KNOWN_FUNCS = {
    "typst", "typstStr", "num2words", "num2wordsAnd", "num2wordsRupees",
    "invoiceGrandTotalWords", "purchaseGrandTotalWords", "vnodeImage", "urlImage",
    "replace", "upper", "lower", "trim", "string", "default", "join",
    "jlist", "jmklist", "jappend", "jlen", "jin", "jnone", "jdefined", "jadd",
    "jsub", "jmul", "jconcat", "jeq", "jne", "jlt", "jgt", "jle", "jge",
    "and", "or", "not", "len", "index", "slice", "print", "printf", "println",
    "html", "js", "urlquery", "call", "eq", "ne", "lt", "le", "gt", "ge",
}


def looks_like_jinja(src: str) -> bool:
    """True when src is Jinja rather than Go template syntax."""
    if "{%" in src or "{#" in src:
        return True
    for m in re.finditer(r"\{\{(.*?)\}\}", src, re.S):
        action = m.group(1).strip().lstrip("-").rstrip("-").strip()
        if not action or action.startswith("/*"):
            continue
        if re.search(r"[A-Za-z0-9_]\(", strip_strings(action)):
            return True
        first = re.match(r"[A-Za-z0-9_]*", action).group(0)
        if not first or first[0].isdigit():
            continue
        if first in GO_KEYWORDS or first in KNOWN_FUNCS:
            continue
        return True
    return False


def strip_strings(text: str) -> str:
    return re.sub(r'"(?:\\.|[^"\\])*"|\'(?:\\.|[^\'\\])*\'|`[^`]*`', '""', text)


# --------------------------------------------------------------------------
# Text level: split into text / {{ }} / {% %} / {# #}
# --------------------------------------------------------------------------

@dataclass
class Part:
    kind: str  # text, expr, stmt, comment
    body: str
    trim_l: bool = False
    trim_r: bool = False
    line: int = 1


CLOSERS = {"{": "}}", "%": "%}", "#": "#}"}
KINDS = {"{": "expr", "%": "stmt", "#": "comment"}


def split_jinja(src: str) -> list[Part]:
    parts: list[Part] = []
    i = 0
    text_start = 0
    line = 1
    n = len(src)
    while i < n:
        if src[i] == "\n":
            line += 1
        if src[i] == "{" and i + 1 < n and src[i + 1] in CLOSERS:
            opener = src[i + 1]
            closer = CLOSERS[opener]
            if i > text_start:
                parts.append(Part("text", src[text_start:i], line=line))
            start_line = line
            j = i + 2
            trim_l = False
            if j < n and src[j] == "-":
                trim_l = True
                j += 1
            k = j
            quote = ""
            found = -1
            while k < n:
                c = src[k]
                if opener != "#" and quote:
                    if c == "\\":
                        k += 2
                        continue
                    if c == quote:
                        quote = ""
                    k += 1
                    continue
                if opener != "#" and c in "\"'":
                    quote = c
                    k += 1
                    continue
                if src.startswith(closer, k):
                    found = k
                    break
                if c == "\n":
                    line += 1
                k += 1
            if found < 0:
                raise ConvertError(f"line {start_line}: unterminated '{{{opener}' block")
            body = src[j:found]
            trim_r = False
            if body.endswith("-"):
                trim_r = True
                body = body[:-1]
            parts.append(Part(KINDS[opener], body.strip(), trim_l, trim_r, start_line))
            i = found + len(closer)
            text_start = i
            continue
        i += 1
    if n > text_start:
        parts.append(Part("text", src[text_start:], line=line))
    return parts


# --------------------------------------------------------------------------
# Expression tokenizer and parser
# --------------------------------------------------------------------------

TWO_CHAR_OPS = {"==", "!=", "<=", ">="}
ONE_CHAR_OPS = set("<>+-*~|.,()[]:")


def tokenize(src: str) -> list[tuple[str, str]]:
    toks: list[tuple[str, str]] = []
    i = 0
    n = len(src)
    while i < n:
        ch = src[i]
        if ch.isspace():
            i += 1
        elif ch in "\"'":
            quote = ch
            i += 1
            out = []
            closed = False
            while i < n:
                if src[i] == "\\" and i + 1 < n:
                    esc = src[i + 1]
                    out.append({"n": "\n", "t": "\t"}.get(esc, esc if esc in "\\\"'" else "\\" + esc))
                    i += 2
                    continue
                if src[i] == quote:
                    i += 1
                    closed = True
                    break
                out.append(src[i])
                i += 1
            if not closed:
                raise ConvertError(f"unterminated string in expression {src!r}")
            toks.append(("str", "".join(out)))
        elif ch.isdigit():
            j = i
            while j < n and (src[j].isdigit() or src[j] == "."):
                j += 1
            toks.append(("num", src[i:j]))
            i = j
        elif ch.isalpha() or ch == "_":
            j = i
            while j < n and (src[j].isalnum() or src[j] == "_"):
                j += 1
            toks.append(("ident", src[i:j]))
            i = j
        elif src[i : i + 2] in TWO_CHAR_OPS:
            toks.append(("op", src[i : i + 2]))
            i += 2
        elif ch in ONE_CHAR_OPS:
            toks.append(("op", ch))
            i += 1
        else:
            raise ConvertError(f"unsupported character {ch!r} in expression {src!r}")
    toks.append(("eof", ""))
    return toks


# AST nodes are tuples: (tag, ...)
class Parser:
    def __init__(self, toks):
        self.toks = toks
        self.pos = 0

    def peek(self):
        return self.toks[self.pos]

    def next(self):
        tok = self.toks[self.pos]
        if tok[0] != "eof":
            self.pos += 1
        return tok

    def is_op(self, text):
        return self.peek() == ("op", text)

    def is_word(self, text):
        return self.peek() == ("ident", text)

    def parse_expr(self):
        """An expression, including inline `a if cond else b`."""
        value = self.parse_or()
        if self.is_word("if"):
            self.next()
            cond = self.parse_or()
            other = ("str", "")
            if self.is_word("else"):
                self.next()
                other = self.parse_expr()
            return ("ternary", cond, value, other)
        return value

    def parse_or(self):
        left = self.parse_and()
        while self.is_word("or"):
            self.next()
            left = ("bin", "or", left, self.parse_and())
        return left

    def parse_and(self):
        left = self.parse_not()
        while self.is_word("and"):
            self.next()
            left = ("bin", "and", left, self.parse_not())
        return left

    def parse_not(self):
        if self.is_word("not"):
            self.next()
            return ("not", self.parse_not())
        return self.parse_compare()

    def parse_compare(self):
        left = self.parse_add()
        while True:
            kind, text = self.peek()
            if kind == "op" and text in ("==", "!=", "<", ">", "<=", ">="):
                self.next()
                left = ("bin", text, left, self.parse_add())
            elif kind == "ident" and text == "in":
                self.next()
                left = ("bin", "in", left, self.parse_add())
            elif kind == "ident" and text == "not" and self.toks[self.pos + 1] == ("ident", "in"):
                self.next()
                self.next()
                left = ("not", ("bin", "in", left, self.parse_add()))
            elif kind == "ident" and text == "is":
                self.next()
                neg = False
                if self.is_word("not"):
                    self.next()
                    neg = True
                name = self.next()
                if name[0] != "ident":
                    raise ConvertError("`is` needs a test name")
                left = ("test", left, name[1], neg)
            else:
                return left

    def parse_add(self):
        left = self.parse_mul()
        while self.peek()[0] == "op" and self.peek()[1] in ("+", "-", "~"):
            op = self.next()[1]
            left = ("bin", op, left, self.parse_mul())
        return left

    def parse_mul(self):
        left = self.parse_unary()
        while self.is_op("*"):
            self.next()
            left = ("bin", "*", left, self.parse_unary())
        return left

    def parse_unary(self):
        if self.is_op("-"):
            self.next()
            return ("neg", self.parse_unary())
        return self.parse_filter()

    def parse_filter(self):
        base = self.parse_postfix()
        while self.is_op("|"):
            self.next()
            name = self.next()
            if name[0] != "ident":
                raise ConvertError("a filter name must follow `|`")
            args = self.parse_args() if self.is_op("(") else []
            base = ("filter", base, name[1], args)
        return base

    def parse_args(self):
        self.next()  # (
        args = []
        while not self.is_op(")"):
            if self.peek()[0] == "eof":
                raise ConvertError("unterminated argument list")
            args.append(self.parse_expr())
            if self.is_op(","):
                self.next()
            elif not self.is_op(")"):
                raise ConvertError("expected `,` or `)` in argument list")
        self.next()  # )
        return args

    def parse_postfix(self):
        x = self.parse_atom()
        while True:
            if self.is_op("."):
                self.next()
                name = self.next()
                if name[0] not in ("ident", "num"):
                    raise ConvertError("an attribute name must follow `.`")
                if self.is_op("("):
                    raise ConvertError(f"method calls such as .{name[1]}(...) are not supported")
                x = ("attr", x, name[1])
            elif self.is_op("["):
                self.next()
                lo = None if self.is_op(":") else self.parse_expr()
                if self.is_op(":"):
                    self.next()
                    hi = None if self.is_op("]") else self.parse_expr()
                    if not self.is_op("]"):
                        raise ConvertError("expected `]`")
                    self.next()
                    x = ("slice", x, lo, hi)
                else:
                    if not self.is_op("]"):
                        raise ConvertError("expected `]`")
                    self.next()
                    x = ("index", x, lo)
            elif self.is_op("("):
                if x[0] != "name":
                    raise ConvertError("only plain function calls are supported")
                x = ("call", x[1], self.parse_args())
            else:
                return x

    def parse_atom(self):
        kind, text = self.next()
        if kind == "str":
            return ("str", text)
        if kind == "num":
            return ("num", text)
        if kind == "ident":
            if text in ("true", "True"):
                return ("bool", True)
            if text in ("false", "False"):
                return ("bool", False)
            if text in ("none", "None"):
                return ("none",)
            return ("name", text)
        if kind == "op" and text == "(":
            x = self.parse_expr()
            if not self.is_op(")"):
                raise ConvertError("expected `)`")
            self.next()
            return x
        if kind == "op" and text == "[":
            items = []
            while not self.is_op("]"):
                if self.peek()[0] == "eof":
                    raise ConvertError("unterminated list")
                items.append(self.parse_expr())
                if self.is_op(","):
                    self.next()
            self.next()
            return ("list", items)
        raise ConvertError(f"unexpected {text!r} in expression")


# --------------------------------------------------------------------------
# Converter
# --------------------------------------------------------------------------

FILTER_FUNCS = {"length": "jlen", "count": "jlen", "d": "default"}
BIN_FUNCS = {
    "and": "and", "or": "or", "==": "jeq", "!=": "jne", "<": "jlt", ">": "jgt",
    "<=": "jle", ">=": "jge", "in": "jin", "+": "jadd", "-": "jsub", "*": "jmul", "~": "jconcat",
}


@dataclass
class Scope:
    vars: dict[str, str] = field(default_factory=dict)
    loop: tuple[str, str] | None = None  # (list var, index var) when the body reads loop.*
    is_for: bool = False  # a `range` scope: the dot is rebound to the element


def is_ident(s: str) -> bool:
    return bool(re.fullmatch(r"[A-Za-z_][A-Za-z0-9_]*", s))


def index_word(s: str, word: str) -> int:
    """Index of a standalone word outside string literals, or -1."""
    quote = ""
    i = 0
    while i < len(s):
        ch = s[i]
        if quote:
            if ch == "\\":
                i += 2
                continue
            if ch == quote:
                quote = ""
            i += 1
            continue
        if ch in "\"'":
            quote = ch
        elif s.startswith(word, i):
            before = i == 0 or not (s[i - 1].isalnum() or s[i - 1] == "_")
            end = i + len(word)
            after = end >= len(s) or not (s[end].isalnum() or s[end] == "_")
            if before and after:
                return i
        i += 1
    return -1


class Converter:
    def __init__(self):
        self.scopes: list[Scope] = [Scope()]
        self.blocks: list[str] = []
        self.seq = 0
        self.line = 1
        # Part index of each `for` statement -> whether its body reads `loop.*`.
        self.loop_used: dict[int, bool] = {}
        self.for_parts: list[int] = []  # stack of part indexes for open for blocks
        self.collect_depth = 0  # >0 while emitting a filter condition inside `range $x := seq`

    def dot_is_root(self) -> bool:
        """True when `.` still points at the root context (no enclosing range)."""
        return self.collect_depth == 0 and not any(s.loop is not None or s.is_for for s in self.scopes)

    def fail(self, msg: str):
        raise ConvertError(f"line {self.line}: {msg}")

    # ---- scopes ----
    def lookup(self, name: str):
        for scope in reversed(self.scopes):
            if name in scope.vars:
                return scope.vars[name]
        return None

    def current_loop(self):
        for scope in reversed(self.scopes):
            if scope.loop:
                return scope.loop
        return None

    # ---- top level ----
    def scan_loop_use(self, parts: list[Part]) -> None:
        """Find which `for` bodies read `loop.*`, so plain loops become a bare `range`."""
        open_fors: list[int] = []
        for idx, part in enumerate(parts):
            if part.kind not in ("expr", "stmt"):
                continue
            words = part.body.split()
            keyword = words[0] if part.kind == "stmt" and words else ""
            if keyword == "endfor":
                if open_fors:
                    open_fors.pop()
                continue
            if keyword == "for":
                self.loop_used[idx] = False
                # `loop` in the header's own sequence expression belongs to the outer loop.
                if open_fors and re.search(r"\bloop\b", strip_strings(part.body)):
                    self.loop_used[open_fors[-1]] = True
                open_fors.append(idx)
                continue
            if open_fors and re.search(r"\bloop\b", strip_strings(part.body)):
                self.loop_used[open_fors[-1]] = True

    def convert(self, src: str) -> str:
        out: list[str] = []
        parts = split_jinja(src)
        self.scan_loop_use(parts)
        for idx, part in enumerate(parts):
            self.line = part.line
            self.part_index = idx
            if part.kind == "text":
                out.append(part.body)
            elif part.kind == "comment":
                if part.trim_l and part.trim_r:
                    out.append("{{- /* */ -}}")
                elif part.trim_l:
                    out.append("{{- /* */}}")
                elif part.trim_r:
                    out.append("{{/* */ -}}")
            elif part.kind == "expr":
                out.append(action(self.expression(part.body), part.trim_l, part.trim_r))
            else:
                out.append(action(self.statement(part.body), part.trim_l, part.trim_r))
        if self.blocks:
            raise ConvertError(f"unclosed {{% {self.blocks[-1]} %}} block")
        return "".join(out)

    # ---- statements ----
    def statement(self, body: str) -> str:
        words = body.split()
        if not words:
            self.fail("empty {% %} statement")
        keyword = words[0]
        rest = body[len(keyword):].strip()
        if keyword == "if":
            cond = self.expression(rest)
            self.blocks.append("if")
            self.scopes.append(Scope())
            return "if " + cond
        if keyword == "elif":
            if not self.blocks or self.blocks[-1] != "if":
                self.fail("elif without a matching if")
            return "else if " + self.expression(rest)
        if keyword == "else":
            if not self.blocks:
                self.fail("else without a matching if or for")
            return "else"
        if keyword == "endif":
            if not self.blocks or self.blocks[-1] != "if":
                self.fail("endif without a matching if")
            self.blocks.pop()
            self.scopes.pop()
            return "end"
        if keyword == "for":
            return self.for_statement(rest)
        if keyword == "endfor":
            if not self.blocks or self.blocks[-1] != "for":
                self.fail("endfor without a matching for")
            self.blocks.pop()
            self.scopes.pop()
            return "end"
        if keyword == "set":
            return self.set_statement(rest)
        self.fail(f"unsupported Jinja statement {{% {keyword} %}}; rewrite it in Go template syntax")

    def set_statement(self, rest: str) -> str:
        eq = rest.find("=")
        if eq < 0:
            self.fail("set needs `name = value`")
        name = rest[:eq].strip()
        if not is_ident(name):
            self.fail(f"unsupported set target {name!r}")
        value = self.expression(rest[eq + 1:].strip())
        existing = self.lookup(name)
        if existing:
            return f"{existing} = {value}"
        go_name = "$" + name
        self.scopes[-1].vars[name] = go_name
        return f"{go_name} := {value}"

    def for_statement(self, rest: str) -> str:
        in_idx = index_word(rest, "in")
        if in_idx < 0:
            self.fail("for needs `for name in sequence`")
        name = rest[:in_idx].strip()
        if not is_ident(name):
            self.fail(f"unsupported loop target {name!r} (only a single name is supported)")
        seq_text = rest[in_idx + 2:].strip()
        filter_text = ""
        if_idx = index_word(seq_text, "if")
        if if_idx >= 0:
            filter_text = seq_text[if_idx + 2:].strip()
            seq_text = seq_text[:if_idx].strip()
        seq = self.expression(seq_text)
        self.seq += 1
        list_var, idx_var, go_name = f"$_list{self.seq}", f"$_i{self.seq}", "$" + name
        uses_loop = self.loop_used.get(self.part_index, True)
        if not filter_text and not uses_loop:
            # The common case reads like hand-written Go: {{ range $line := .Lines }}
            header = f"range {go_name} := {seq}"
            scope = Scope(vars={name: go_name}, is_for=True)
        elif not filter_text:
            header = f"{list_var} := {seq} }}}}{{{{ range {idx_var}, {go_name} := {list_var}"
            scope = Scope(vars={name: go_name}, loop=(list_var, idx_var), is_for=True)
        else:
            # Collect matching items first so loop.last/length describe the filtered sequence.
            self.scopes.append(Scope(vars={name: go_name}, is_for=True))
            try:
                cond = self.expression(filter_text)
            finally:
                self.scopes.pop()
            header = (
                f"{list_var} := jlist }}}}{{{{ range {go_name} := {seq} }}}}"
                f"{{{{ if {cond} }}}}{{{{ {list_var} = jappend {list_var} {go_name} }}}}"
                f"{{{{ end }}}}{{{{ end }}}}{{{{ range {idx_var}, {go_name} := {list_var}"
            )
            scope = Scope(vars={name: go_name}, loop=(list_var, idx_var), is_for=True)
        self.blocks.append("for")
        self.scopes.append(scope)
        return header

    # ---- expressions ----
    def expression(self, src: str) -> str:
        try:
            parser = Parser(tokenize(src))
            ast = parser.parse_expr()
            if parser.peek()[0] != "eof":
                raise ConvertError(f"unexpected {parser.peek()[1]!r} in expression {src!r}")
            return self.emit(ast, True)
        except ConvertError as exc:
            self.fail(str(exc))

    def emit(self, node, top: bool = False) -> str:
        def wrap(text: str) -> str:
            return text if top else f"({text})"

        tag = node[0]
        if tag == "str":
            return json.dumps(node[1], ensure_ascii=False)
        if tag == "num":
            return node[1]
        if tag == "bool":
            return "true" if node[1] else "false"
        if tag == "none":
            return "nil"
        if tag == "list":
            items = " ".join(self.emit(item) for item in node[1])
            return wrap(f"jmklist {items}".strip())
        if tag == "name":
            local = self.lookup(node[1])
            if local:
                return local
            return ("." if self.dot_is_root() else "$.") + node[1]
        if tag == "attr":
            base, name = node[1], node[2]
            if base == ("name", "loop") and self.lookup("loop") is None:
                return self.loop_attr(name)
            if not is_ident(name):
                return wrap(f"index {self.emit(base)} {json.dumps(name)}")
            return f"{self.emit(base)}.{name}"
        if tag == "index":
            return wrap(f"index {self.emit(node[1])} {self.emit(node[2])}")
        if tag == "ternary":
            return wrap(f"jif {self.emit(node[1])} {self.emit(node[2])} {self.emit(node[3])}")
        if tag == "slice":
            lo = "nil" if node[2] is None else self.emit(node[2])
            hi = "nil" if node[3] is None else self.emit(node[3])
            return wrap(f"jslice {self.emit(node[1])} {lo} {hi}")
        if tag == "call":
            return self.emit_call(node[1], None, node[2], wrap, top)
        if tag == "filter":
            return self.emit_call(FILTER_FUNCS.get(node[2], node[2]), node[1], node[3], wrap, top)
        if tag == "not":
            return wrap("not " + self.emit(node[1]))
        if tag == "neg":
            return wrap("jsub 0 " + self.emit(node[1]))
        if tag == "test":
            x = self.emit(node[1])
            test = {
                "defined": f"jdefined {x}",
                "undefined": f"not (jdefined {x})",
                "none": f"jnone {x}",
            }.get(node[2])
            if test is None:
                raise ConvertError(f"unsupported test `is {node[2]}`")
            return wrap(f"not ({test})" if node[3] else test)
        if tag == "bin":
            return wrap(f"{BIN_FUNCS[node[1]]} {self.emit(node[2])} {self.emit(node[3])}")
        raise ConvertError("unsupported expression")

    def emit_call(self, fn, base, args, wrap, top: bool) -> str:
        parts = [fn]
        if base is not None:
            parts.append(self.emit(base))
        parts.extend(self.emit(a) for a in args)
        if len(parts) == 1:
            return fn if top else f"({fn})"
        return wrap(" ".join(parts))

    def loop_attr(self, name: str) -> str:
        loop = self.current_loop()
        if loop is None:
            raise ConvertError(f"`loop.{name}` used outside a for loop")
        list_var, idx_var = loop
        table = {
            "index": f"(jadd {idx_var} 1)",
            "index0": idx_var,
            "first": f"(jeq {idx_var} 0)",
            "last": f"(jeq (jadd {idx_var} 1) (jlen {list_var}))",
            "length": f"(jlen {list_var})",
        }
        if name not in table:
            raise ConvertError(f"unsupported loop attribute `loop.{name}`")
        return table[name]


def action(body: str, trim_l: bool, trim_r: bool) -> str:
    return "{{" + ("- " if trim_l else " ") + body + (" -" if trim_r else " ") + "}}"


def convert_jinja(src: str) -> str:
    return Converter().convert(src)


def ensure_go_template(src: str) -> tuple[str, bool]:
    """Return (template, changed). Go templates pass through unchanged."""
    if not looks_like_jinja(src):
        return src, False
    return convert_jinja(src), True


# --------------------------------------------------------------------------
# Command line
# --------------------------------------------------------------------------

DEFAULT_TARGETS = [
    "finance_invoices.invoice_preferences.invoice_pdf_template",
    "finance_purchases.purchase_preferences.purchase_pdf_template",
    "inventory.inventory_preferences.movement_in_template",
    "inventory.inventory_preferences.movement_out_template",
    "hr.hr_preferences.employee_id_format",
    "hr.hr_preferences.id_card_format",
]


def cmd_convert(args) -> int:
    status = 0
    for path in args.files:
        src = sys.stdin.read() if path == "-" else open(path, encoding="utf-8").read()
        try:
            converted, changed = ensure_go_template(src)
        except ConvertError as exc:
            print(f"{path}: {exc}", file=sys.stderr)
            status = 1
            continue
        if args.check:
            if changed:
                print(f"{path}: Jinja template", file=sys.stderr)
                status = 1
        elif args.in_place and path != "-":
            if changed:
                with open(path, "w", encoding="utf-8") as fh:
                    fh.write(converted)
                print(f"{path}: converted", file=sys.stderr)
            else:
                print(f"{path}: already a Go template", file=sys.stderr)
        else:
            sys.stdout.write(converted)
    return status


def psql(url: str, sql: str) -> str:
    proc = subprocess.run(
        ["psql", url, "-X", "-q", "-At", "-v", "ON_ERROR_STOP=1"],
        input=sql, text=True, capture_output=True,
    )
    if proc.returncode != 0:
        raise SystemExit(f"psql failed: {proc.stderr.strip()}")
    return proc.stdout


def dollar_quote(text: str) -> str:
    n = 0
    while True:
        tag = f"$jt{n}$"
        if tag not in text:
            return f"{tag}{text}{tag}"
        n += 1


def cmd_db(args) -> int:
    url = args.database_url or os.environ.get("DATABASE_URL")
    if not url:
        raise SystemExit("set --database-url or DATABASE_URL")
    targets = args.target or DEFAULT_TARGETS
    updates: list[tuple[str, str, int, str, str]] = []
    failed = False
    for target in targets:
        schema, table, column = target.split(".")
        rows = psql(
            url,
            f"SELECT json_build_object('id', id, 'src', {column})::text "
            f"FROM {schema}.{table} WHERE {column} IS NOT NULL AND {column} <> '' ORDER BY id;",
        )
        for line in filter(None, rows.splitlines()):
            row = json.loads(line)
            label = f"{target} id={row['id']}"
            try:
                converted, changed = ensure_go_template(row["src"])
            except ConvertError as exc:
                print(f"{label}: cannot convert: {exc}", file=sys.stderr)
                failed = True
                continue
            if not changed:
                print(f"{label}: already a Go template")
                continue
            print(f"{label}: converted ({len(row['src'])} -> {len(converted)} chars)")
            updates.append((f"{schema}.{table}", column, row["id"], row["src"], converted))
    if not updates:
        return 1 if failed else 0
    if args.dry_run:
        print(f"dry run: {len(updates)} row(s) would change")
        return 1 if failed else 0
    stamp = datetime.datetime.now().strftime("%Y%m%d-%H%M%S")
    backup = f"jinja_template_backup_{stamp}.json"
    with open(backup, "w", encoding="utf-8") as fh:
        json.dump(
            [{"table": t, "column": c, "id": i, "original": o} for t, c, i, o, _ in updates],
            fh, indent=2, ensure_ascii=False,
        )
    print(f"original templates saved to {backup}")
    sql = ["BEGIN;"]
    for table, column, row_id, _orig, new in updates:
        sql.append(f"UPDATE {table} SET {column} = {dollar_quote(new)} WHERE id = {int(row_id)};")
    sql.append("COMMIT;")
    psql(url, "\n".join(sql))
    print(f"updated {len(updates)} row(s)")
    return 1 if failed else 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = parser.add_subparsers(dest="command", required=True)
    conv = sub.add_parser("convert", help="convert template files")
    conv.add_argument("files", nargs="+")
    conv.add_argument("-i", "--in-place", action="store_true")
    conv.add_argument("--check", action="store_true", help="exit 1 if a file is Jinja")
    conv.set_defaults(func=cmd_convert)
    db = sub.add_parser("db", help="convert saved template rows through psql")
    db.add_argument("--database-url")
    db.add_argument("--dry-run", action="store_true")
    db.add_argument("--target", action="append", help="schema.table.column (repeatable; default: all PDF templates)")
    db.set_defaults(func=cmd_db)
    args = parser.parse_args()
    return args.func(args)


if __name__ == "__main__":
    sys.exit(main())
