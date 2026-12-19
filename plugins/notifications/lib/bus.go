// Package lib implements the lariv.notifications plugin, which registers the
// <lariv-notifications-button> custom element and pins a browser Notification
// permission button to the topbar for signed-in users.
//
// Bus keys consumed:
//
//	html_frags          *map[string]httplib.HTMLFrag          (from lariv.http_server)
//	web_components      *map[string]webcomponents.Component   (from lariv.web_components)
//	topbar_buttons      *[]webcomponents.TopbarButton         (from lariv.web_components; via AddTopbarButton)
//	users.current_user  func(context.Context) (int64, string, bool, bool) (from lariv.users)
//
// Bus entries published:
//
//	web_components["lariv-notifications-button"]  permission button custom element (Provide)
//	html_frags["lariv.notifications.button"]      topbar fragment for signed-in viewers (Register)
//	topbar_buttons["notifications.permission"]    topbar bell pin at Order 40 (Register)
//
// After Notification.requestPermission() resolves, the button dispatches
// lariv:notifications-permission on document with detail { permission } (any
// resolved state, such as "granted", "denied", or "default"). Other plugins,
// including tasks push, subscribe to this event.
package lib

const busNamespace = "notifications"
