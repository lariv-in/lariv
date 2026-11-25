package lib

import "github.com/lariv-in/lariv/plugins/users/lib/fragments"

// Breadcrumb trails. Every trail starts at All Users and ends with the current
// page. The last crumb is rendered without a link. The hrefs come from links,
// which resolveLinks fills from the routes map. For a user trail, links must be
// resolved for that user.

func allUsersCrumb(links pageLinks) fragments.Crumb {
	return fragments.Crumb{Label: "All Users", Href: links.Users}
}

func listCrumbs(links pageLinks) []fragments.Crumb {
	return []fragments.Crumb{allUsersCrumb(links)}
}

func newUserCrumbs(links pageLinks) []fragments.Crumb {
	return []fragments.Crumb{allUsersCrumb(links), {Label: "New user", Href: links.New}}
}

func userCrumbs(links pageLinks, user User) []fragments.Crumb {
	return []fragments.Crumb{allUsersCrumb(links), {Label: user.Name, Href: links.User}}
}

func editUserCrumbs(links pageLinks, user User) []fragments.Crumb {
	return []fragments.Crumb{
		allUsersCrumb(links),
		{Label: user.Name, Href: links.User},
		{Label: "Edit", Href: links.UserEdit},
	}
}

func userPasswordCrumbs(links pageLinks, user User) []fragments.Crumb {
	return []fragments.Crumb{
		allUsersCrumb(links),
		{Label: user.Name, Href: links.User},
		{Label: "Change password", Href: links.UserPassword},
	}
}

func profileCrumbs(links pageLinks) []fragments.Crumb {
	return []fragments.Crumb{{Label: "Profile", Href: links.Self}}
}

func profileEditCrumbs(links pageLinks) []fragments.Crumb {
	return []fragments.Crumb{
		{Label: "Profile", Href: links.Self},
		{Label: "Edit", Href: links.SelfEdit},
	}
}

func selfPasswordCrumbs(links pageLinks) []fragments.Crumb {
	return []fragments.Crumb{
		{Label: "Profile", Href: links.Self},
		{Label: "Change password", Href: links.SelfPassword},
	}
}

func (s pageState) withCrumbs(crumbs []fragments.Crumb) pageState {
	s.Crumbs = crumbs
	return s
}

// documentCrumbs is the trail a document page renders. A page without a
// defined path falls back to a single crumb with its title.
func documentCrumbs(state pageState) []fragments.Crumb {
	if len(state.Crumbs) > 0 {
		return state.Crumbs
	}
	return []fragments.Crumb{{Label: state.Title}}
}
