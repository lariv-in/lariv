package lib_test

import (
	"fmt"

	"github.com/lariv-in/lariv/core"
	pwalib "github.com/lariv-in/lariv/plugins/pwa/lib"
)

func ExamplePwaConfigSet_Resolve() {
	set := pwalib.PwaConfigSet{
		PwaConfig: pwalib.PwaConfig{
			AppName:  "Lariv",
			AppScope: "/",
			AppIcons: []pwalib.PwaIconConfig{{Src: "/static/pwa/icon.png", Sizes: "192x192"}},
		},
		Apps: []pwalib.PwaConfig{
			{AppName: "Kiosk", AppScope: "/kiosk/", StaticDir: "./kiosk"},
			{AppName: "Duplicate Kiosk", AppScope: "/kiosk"},
			{AppName: "Orders", AppScope: "/kiosk/orders/"},
		},
	}.Sanitize()

	cfg := set.Resolve("/kiosk/orders/42")
	kiosk := set.Resolve("/kiosk/home")
	fmt.Println("extra apps:", len(set.Apps))
	fmt.Println("orders app:", cfg.AppName, "sw scope:", pwalib.ResolveSWScope(set, "/kiosk/orders/42"))
	fmt.Println("kiosk icon:", pwalib.RewriteStaticSrc(nil, "/static/pwa/icon.png", kiosk))
	fmt.Println("root icon purpose:", set.AppIcons[0].Purpose)

	// Output:
	// extra apps: 2
	// orders app: Orders sw scope: /kiosk/orders/
	// kiosk icon: /static/pwa/icon.png?scope=/kiosk
	// root icon purpose: any
}

func ExampleRegisterServiceWorker() {
	app := &core.App{}
	_ = pwalib.RegisterServiceWorker(app, pwalib.ServiceWorkerModule{
		Path:   "/sw/z.js",
		Source: "console.log('z');",
		Order:  10,
	})
	_ = pwalib.RegisterServiceWorker(app, pwalib.ServiceWorkerModule{
		Path:   "/sw/a.js",
		Source: "console.log('a');",
		Order:  10,
	})
	_ = pwalib.RegisterServiceWorker(app, pwalib.ServiceWorkerModule{
		Path:   "/sw/core.js",
		Source: "console.log('core');",
		Order:  0,
	})
	_ = pwalib.RegisterServiceWorker(app, pwalib.ServiceWorkerModule{
		Path:   "/sw/core.js",
		Source: "console.log('ignored duplicate');",
		Order:  99,
	})

	fmt.Print(pwalib.EntryScript(app))

	// Output:
	// import "/sw/core.js";
	// import "/sw/a.js";
	// import "/sw/z.js";
}

func ExampleAppleHead() {
	tags := pwalib.AppleHead(pwalib.PwaConfig{
		AppName:      "Lariv Portal",
		AppShortName: "Lariv",
		AppIcons:     []pwalib.PwaIconConfig{{Src: "/static/pwa/icon-192.png", Sizes: "192x192"}},
	})
	fmt.Println(tags)

	// Output:
	// <meta name="mobile-web-app-capable" content="yes"><meta name="apple-mobile-web-app-capable" content="yes"><meta name="apple-mobile-web-app-status-bar-style" content="default"><meta name="apple-mobile-web-app-title" content="Lariv"><link rel="apple-touch-icon" href="/static/pwa/icon-192.png" sizes="192x192">
}
