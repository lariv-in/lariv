package lib

// The notifications plugin reads and publishes these keys on core.App.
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
//	web_components["lariv-notifications-button"] permission button custom element.
//	html_frags["lariv.notifications.button"]     topbar fragment for signed-in viewers.
//	topbar_buttons["notifications.permission"]   bell that asks for Notification permission.
//
// When the viewer grants permission, the button dispatches lariv:notifications-permission
// on document. Other plugins, including tasks push, subscribe in response.
const busNamespace = "notifications"
