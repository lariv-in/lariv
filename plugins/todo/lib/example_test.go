package lib_test

import (
	"fmt"

	"github.com/lariv-in/lariv/core"
	todolib "github.com/lariv-in/lariv/plugins/todo/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func ExampleApplySplice() {
	fmt.Println(todolib.ApplySplice("hi", 1, 0, "X"))
	fmt.Println(todolib.ApplySplice("hi", 1, 1, ""))
	fmt.Println(todolib.ApplySplice("hi", 50, 0, "!"))
	fmt.Println(todolib.ApplySplice("hi", 1, 10, ""))
	fmt.Println(todolib.ApplySplice("a👍b", 1, 1, "X"))
	// Output:
	// hXi
	// h
	// hi!
	// h
	// aXb
}

func ExampleParseIncoming() {
	syncMsg, err := todolib.ParseIncoming(`{"type":"sync","ops":[{"type":"create","op_id":"1","client_id":"c1","title":"milk"}]}`)
	fmt.Println("sync:", syncMsg.Sync, "ops:", len(syncMsg.Ops), "client:", syncMsg.Ops[0].ClientID, "err:", err)

	opMsg, err := todolib.ParseIncoming(`{"type":"move","op_id":"2","client_id":"c1","index":0}`)
	fmt.Println("sync:", opMsg.Sync, "type:", opMsg.Ops[0].Type, "index:", opMsg.Ops[0].Index, "err:", err)

	_, err = todolib.ParseIncoming(`{"type":"unknown"}`)
	fmt.Println("err:", err)
	// Output:
	// sync: true ops: 1 client: c1 err: <nil>
	// sync: false type: move index: 0 err: <nil>
	// err: invalid op: unknown
}

func ExampleHub() {
	hub := todolib.NewHub()
	unlock := hub.LockPage(7)
	sub := hub.Subscribe(7)
	defer sub.Close()

	// Buffer capacity is 256; publishing one extra event marks the subscriber lagged.
	for range 257 {
		hub.Publish(7, todolib.ServerEvent{})
	}
	fmt.Println("queued:", len(sub.C), "lagged:", sub.Lagged())

	sub.Drain()
	unlock()
	fmt.Println("after drain queued:", len(sub.C), "lagged:", sub.Lagged())
	// Output:
	// queued: 256 lagged: true
	// after drain queued: 0 lagged: false
}

func ExampleRegisterComponents() {
	app := &core.App{}
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")

	if err := todolib.RegisterComponents(app); err != nil {
		fmt.Println("err:", err)
		return
	}
	reg, _ := app.GetItem[*map[string]webcomponents.Component]("web_components")
	_, ok := (*reg)["lariv-todo-checklist"]
	fmt.Println("registered:", ok)
	// Output:
	// registered: true
}
