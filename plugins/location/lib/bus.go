package lib

// The location plugin reads and publishes these keys on core.App.
//
// Consumed:
//
//	html_frags          fragment registry, set by lariv.http_server.
//	web_components      custom element registry, set by lariv.web_components.
//	topbar_buttons      topbar button collection, set by lariv.web_components.
//	users.current_user  effective user id, role, and superuser flag.
//
// Published:
//
//	web_components["lariv-location-button"] permission button custom element.
//	html_frags["lariv.location.button"]     topbar fragment for signed-in viewers.
//	topbar_buttons["location.permission"]   pin that asks for coarse and fine location.
//
// When the viewer answers, the button dispatches lariv:location-permission on document.
// detail.permission is "granted", "denied", or "prompt". detail.coarse and detail.fine
// report each accuracy request as "granted", "denied", or "error". Other plugins,
// including hr attendance, subscribe in response.
const busNamespace = "location"
