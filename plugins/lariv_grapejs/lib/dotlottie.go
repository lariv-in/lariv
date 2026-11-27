package lib

import "strings"

const (
	DotLottieCDNVersion = "0.9.17"
	DotLottieCDNURL     = "https://unpkg.com/@lottiefiles/dotlottie-wc@0.9.17/dist/dotlottie-wc.js"
	DotLottieScriptAttr = "data-lariv-dotlottie"
)

func dotLottieScriptTag() string {
	return `<script type="module" src="` + DotLottieCDNURL + `" ` + DotLottieScriptAttr + `></script>`
}

// InjectDotLottieScript inserts the pinned DotLottie CDN script when HTML uses <dotlottie-wc>
// and the loader script is not already present.
func InjectDotLottieScript(htmlDoc string) string {
	lower := strings.ToLower(htmlDoc)
	if !strings.Contains(lower, "dotlottie-wc") {
		return htmlDoc
	}
	if strings.Contains(lower, DotLottieScriptAttr) {
		return htmlDoc
	}
	tag := dotLottieScriptTag()
	if idx := strings.LastIndex(lower, "</body>"); idx >= 0 {
		return htmlDoc[:idx] + tag + "\n" + htmlDoc[idx:]
	}
	return htmlDoc + "\n" + tag + "\n"
}
