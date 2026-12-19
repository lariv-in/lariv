package lib_test

import (
	"fmt"
	"strings"

	mdlib "github.com/lariv-in/lariv/plugins/lariv_markdown/lib"
)

func ExampleRenderSafe() {
	src := "# Hello\n\n**bold** and ~~old~~\n\n<script>alert(1)</script>\n\n[ok](https://example.com) [bad](javascript:alert(1))"
	out := mdlib.RenderSafe(src)
	fmt.Println("heading:", strings.Contains(out, `<h1 id="hello">Hello</h1>`))
	fmt.Println("formatting:", strings.Contains(out, `<p><strong>bold</strong> and <del>old</del></p>`))
	fmt.Println("safe link:", strings.Contains(out, `<a href="https://example.com">ok</a>`))
	fmt.Println("bad link neutralized:", strings.Contains(out, `<tt>bad</tt>`))
	fmt.Println("script stripped:", !strings.Contains(out, "script") && !strings.Contains(out, "alert(1)"))
	// Output:
	// heading: true
	// formatting: true
	// safe link: true
	// bad link neutralized: true
	// script stripped: true
}

func ExampleRenderSafe_alignedAndStyle() {
	src := `<p style="text-align: center">Centered **text**</p>

<div class="note" onclick="alert(1)" style="color: red; text-align: right">Keep</div>`
	fmt.Print(mdlib.RenderSafe(src))
	// Output:
	// <p style="text-align: center">Centered <strong>text</strong></p>
	// <p></p><div class="note" style="text-align: right">Keep</div><p></p>
}
