"""Tests for jinja_to_gotemplate.py. Run: cd scripts && python3 -m unittest test_jinja_to_gotemplate"""

import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from jinja_to_gotemplate import ConvertError, convert_jinja, ensure_go_template, looks_like_jinja  # noqa: E402


class ConvertTests(unittest.TestCase):
    def test_variable_and_filter(self):
        self.assertEqual(convert_jinja("{{ Name|typst }}"), "{{ typst .Name }}")
        self.assertEqual(convert_jinja("{{ a.b.c }}"), "{{ .a.b.c }}")

    def test_function_call(self):
        self.assertEqual(convert_jinja("{{ vnodeImage(Logo) }}"), "{{ vnodeImage .Logo }}")
        self.assertEqual(convert_jinja("{{ invoiceGrandTotalWords() }}"), "{{ invoiceGrandTotalWords }}")

    def test_if_elif_else(self):
        got = convert_jinja('{% if t == "a" %}A{% elif t == "b" %}B{% else %}C{% endif %}')
        self.assertEqual(got, '{{ if jeq .t "a" }}A{{ else if jeq .t "b" }}B{{ else }}C{{ end }}')

    def test_boolean_operators(self):
        self.assertEqual(
            convert_jinja("{% if a and not b or c %}x{% endif %}"),
            "{{ if or (and .a (not .b)) .c }}x{{ end }}",
        )

    def test_plain_for_is_a_bare_range(self):
        self.assertEqual(
            convert_jinja("{% for l in Lines %}{{ l.Name }}{% endfor %}"),
            "{{ range $l := .Lines }}{{ $l.Name }}{{ end }}",
        )

    def test_root_access_inside_a_loop_uses_dollar(self):
        got = convert_jinja("{% for l in Lines %}{{ l.Name }}{{ Currency }}{% endfor %}")
        self.assertIn("{{ $.Currency }}", got)

    def test_loop_variables(self):
        got = convert_jinja("{% for l in Lines %}{% if not loop.last %}, {% endif %}{% endfor %}")
        self.assertIn("jlen $_list1", got)
        self.assertIn("range $_i1, $l := $_list1", got)
        first = convert_jinja("{% for l in Lines %}{{ loop.index }}{% endfor %}")
        self.assertIn("jadd $_i1 1", first)

    def test_filtered_loop_collects_first(self):
        got = convert_jinja("{% for s in Sites if s.Name %}{{ s.Name }}{% if not loop.last %},{% endif %}{% endfor %}")
        self.assertIn("jappend", got)
        self.assertIn("jlen $_list1", got)

    def test_set(self):
        self.assertEqual(
            convert_jinja('{% set n = a or b or "" %}{{ n }}'),
            '{{ $n := or (or .a .b) "" }}{{ $n }}',
        )

    def test_ternary_and_slice_and_format(self):
        self.assertEqual(convert_jinja("{{ a if c else b }}"), "{{ jif .c .a .b }}")
        self.assertEqual(convert_jinja("{{ s[:4] }}"), "{{ jslice .s nil 4 }}")
        self.assertEqual(convert_jinja("{{ s[1:] }}"), "{{ jslice .s 1 nil }}")
        self.assertEqual(convert_jinja('{{ "%05d"|format(u.id) }}'), '{{ format "%05d" .u.id }}')

    def test_whitespace_control_and_comments(self):
        self.assertEqual(convert_jinja("a {%- if x -%} b {%- endif %}"), "a {{- if .x -}} b {{- end }}")
        self.assertEqual(convert_jinja("a{# note #}b"), "ab")

    def test_in_and_tests(self):
        self.assertEqual(convert_jinja('{% if "a" in xs %}y{% endif %}'), '{{ if jin "a" .xs }}y{{ end }}')
        self.assertEqual(convert_jinja("{% if x is defined %}y{% endif %}"), "{{ if jdefined .x }}y{{ end }}")
        self.assertEqual(convert_jinja("{% if x is not none %}y{% endif %}"), "{{ if not (jnone .x) }}y{{ end }}")

    def test_string_escapes(self):
        self.assertEqual(convert_jinja('{{ e | replace("@", "\\\\@") }}'), '{{ replace .e "@" "\\\\@" }}')

    def test_literal_text_passes_through(self):
        typst = '#set page(paper: "a4")\n#let x = (1, 2)\n'
        self.assertEqual(convert_jinja(typst), typst)

    def test_unsupported_constructs_stop_with_a_line_number(self):
        for src in ("{% macro m() %}{% endmacro %}", "{% include 'x' %}", "{{ x.split(',') }}"):
            with self.assertRaises(ConvertError, msg=src):
                convert_jinja(src)
        with self.assertRaisesRegex(ConvertError, "line 2"):
            convert_jinja("ok\n{% block b %}")

    def test_unbalanced_blocks_are_rejected(self):
        with self.assertRaises(ConvertError):
            convert_jinja("{% if a %}x")
        with self.assertRaises(ConvertError):
            convert_jinja("x{% endif %}")


class DetectTests(unittest.TestCase):
    def test_go_templates_are_left_alone(self):
        for src in ("{{ if .A }}x{{ end }}", "{{ .Name }}", "{{ typst .Name }}", "plain text", "{{ range .L }}{{ end }}"):
            self.assertFalse(looks_like_jinja(src), src)
            self.assertEqual(ensure_go_template(src), (src, False))

    def test_jinja_is_detected(self):
        for src in ("{% if a %}{% endif %}", "{# c #}", "{{ Name }}", "{{ f(x) }}", "{{ a|typst }}"):
            self.assertTrue(looks_like_jinja(src), src)

    def test_conversion_is_idempotent(self):
        once, changed = ensure_go_template("{% if a %}{{ b|typst }}{% endif %}")
        self.assertTrue(changed)
        self.assertEqual(ensure_go_template(once), (once, False))


if __name__ == "__main__":
    unittest.main()
