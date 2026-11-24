package lib

import "github.com/lariv-in/lariv/plugins/users/lib/fragments"

// Breadcrumb trails. Every trail starts at All Users and ends with the current
// page. The last crumb is rendered without a link.

func allUsersCrumb() fragments.Crumb {
	return fragments.Crumb{Label: "All Users", Href: pathUsers}
}

func listCrumbs() []fragments.Crumb {
	return []fragments.Crumb{allUsersCrumb()}
}

func newUserCrumbs() []fragments.Crumb {
	return []fragments.Crumb{allUsersCrumb(), {Label: "New user", Href: pathNew}}
}

func userCrumbs(user User) []fragments.Crumb {
	return []fragments.Crumb{allUsersCrumb(), {Label: user.Name, Href: userPath(user.ID, "")}}
}

func editUserCrumbs(user User) []fragments.Crumb {
	return []fragments.Crumb{
		allUsersCrumb(),
		{Label: user.Name, Href: userPath(user.ID, "")},
		{Label: "Edit", Href: userPath(user.ID, "/edit")},
	}
}

func userPasswordCrumbs(user User) []fragments.Crumb {
	return []fragments.Crumb{
		allUsersCrumb(),
		{Label: user.Name, Href: userPath(user.ID, "")},
		{Label: "Change password", Href: userPath(user.ID, "/password")},
	}
}

func profileCrumbs() []fragments.Crumb {
	return []fragments.Crumb{{Label: "Profile", Href: pathSelf}}
}

func profileEditCrumbs() []fragments.Crumb {
	return []fragments.Crumb{
		{Label: "Profile", Href: pathSelf},
		{Label: "Edit", Href: pathSelfEdit},
	}
}

func selfPasswordCrumbs() []fragments.Crumb {
	return []fragments.Crumb{
		{Label: "Profile", Href: pathSelf},
		{Label: "Change password", Href: pathSelfPassword},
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
