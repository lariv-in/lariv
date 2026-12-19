// Package lib implements the lariv.location plugin, which registers the
// <lariv-location-button> custom element and pins a geolocation permission
// button to the topbar for signed-in users.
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
//	web_components["lariv-location-button"]  permission button custom element (Provide)
//	html_frags["lariv.location.button"]      topbar fragment for signed-in viewers (Register)
//	topbar_buttons["location.permission"]    topbar pin at Order 50 (Register)
//
// When the viewer responds to the geolocation prompt, the button dispatches
// lariv:location-permission on document with detail { permission, coarse, fine }.
// Permission is "granted", "denied", or "prompt"; coarse and fine are each
// "granted", "denied", or "error". Other plugins, including hr attendance,
// subscribe to this event.
package lib

const busNamespace = "location"
