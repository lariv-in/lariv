package lib_test

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/lariv-in/lariv/core"
	llmlib "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
)

func ExampleNewContextUsageView() {
	cu := llmlib.NewContextUsageView(800_000, 1_000_000)
	payload := llmlib.ContextUsagePayload(7, cu.Used, cu.Max)

	fmt.Println("used:", llmlib.FormatTokenCount(cu.Used))
	fmt.Println("max:", llmlib.FormatTokenCount(cu.Max))
	fmt.Println("percent:", cu.Percent())
	fmt.Println("class:", cu.ProgressClass())
	fmt.Println("compact:", cu.AtOrOverThreshold(llmlib.DefaultCompactionThresholdPct))
	fmt.Println("payload_used:", payload["used"], "payload_max:", payload["max"])

	// Output:
	// used: 800k
	// max: 1M
	// percent: 80
	// class: progress-warning
	// compact: true
	// payload_used: 800k payload_max: 1M
}

func ExampleRegisterTool() {
	app := &core.App{}
	llmlib.SeedExtensions(app)

	noop := func(context.Context, *core.App, llmlib.ToolContext, json.RawMessage) (any, error) {
		return map[string]any{"ok": true}, nil
	}
	llmlib.RegisterTool(app, llmlib.ToolDefinition{Name: "zeta", Description: "Second", Execute: noop})
	llmlib.RegisterTool(app, llmlib.ToolDefinition{Name: "alpha", Description: "First", Execute: noop})

	defs := llmlib.ListTools(app)
	fmt.Println("first:", defs[0].Name, "second:", defs[1].Name)
	fmt.Println("api_tools:", len(llmlib.BuildInteractionTools(app)))
	_, found := llmlib.GetTool(app, "alpha")
	fmt.Println("found_alpha:", found)

	// Output:
	// first: alpha second: zeta
	// api_tools: 2
	// found_alpha: true
}

func ExampleClassifyPartKind() {
	textKind, err1 := llmlib.ClassifyPartKind(llmlib.SessionMessagePart{
		Text: &llmlib.PartText{Text: "hello"},
	})
	fnKind, err2 := llmlib.ClassifyPartKind(llmlib.SessionMessagePart{
		FunctionCall: &llmlib.PartFunctionCall{Name: "run_script"},
	})
	_, emptyErr := llmlib.ClassifyPartKind(llmlib.SessionMessagePart{})

	fmt.Println(textKind, err1)
	fmt.Println(fnKind, err2)
	fmt.Println("empty_err:", emptyErr != nil)

	// Output:
	// text <nil>
	// function_call <nil>
	// empty_err: true
}

func ExampleResolveChatModel() {
	app := &core.App{}
	app.SetItem(&llmlib.Config{
		ChatModel:         "gemini-2.5-pro",
		DummyGeminiAPIKey: "models-only-key",
	}, "config", "llm_assistant")

	prefs := llmlib.Preferences{}
	fmt.Println("chat:", llmlib.ResolveChatModel(app, prefs))
	fmt.Println("compactor:", llmlib.ResolveCompactorModel(app, prefs))
	fmt.Println("inference_key_empty:", llmlib.ResolveAPIKey(prefs) == "")
	fmt.Println("models_key:", llmlib.ResolveDummyAPIKey(app, prefs))

	// Output:
	// chat: gemini-2.5-pro
	// compactor: gemini-2.5-pro
	// inference_key_empty: true
	// models_key: models-only-key
}
