// Package fragments provides the templ UI components, view structs, context
// overlay helpers, and HTML fragment registry names for the lariv.users plugin.
package fragments

// Registered HTML fragment names published by lariv.users on http_server's
// html_frags registry.
const (
	FragDocument          = "lariv.users.document"
	FragNav               = "lariv.users.nav"
	FragCard              = "lariv.users.card"
	FragTopbar            = "lariv.users.topbar"
	FragSidebar           = "lariv.users.sidebar"
	FragUnauthorized      = "lariv.users.unauthorized"
	FragUnauthenticated   = "lariv.users.unauthenticated"
	FragModal             = "lariv.users.modal"
	FragMiniForm          = "lariv.users.mini_form"
	FragEffectiveSwitcher = "lariv.users.effective_switcher"
	FragMenuItem          = "lariv.users.menu_item"
	FragDetailNav         = "lariv.users.detail_nav"
	FragSelfNav           = "lariv.users.self_nav"
	FragErrorText         = "lariv.users.error_text"
	FragField             = "lariv.users.field"
	FragHiddenField       = "lariv.users.hidden_field"
	FragOption            = "lariv.users.option"
	FragRoleSelect        = "lariv.users.role_select"
	FragTimezoneSelect    = "lariv.users.timezone_select"
	FragDisplayField      = "lariv.users.display_field"
	FragUserFields        = "lariv.users.user_fields"
	FragUserForm          = "lariv.users.user_form"
	FragLoginForm         = "lariv.users.login_form"
	FragPasswordForm      = "lariv.users.password_form"
	FragListForm          = "lariv.users.list_form"
	FragListTable         = "lariv.users.list_table"
	FragColumnPicker      = "lariv.users.column_picker"
	FragFilterInput       = "lariv.users.filter_input"
	FragSortLink          = "lariv.users.sort_link"
	FragUserRow           = "lariv.users.user_row"
	FragPagination        = "lariv.users.pagination"
	FragPicker            = "lariv.users.picker"
	FragUserDetail        = "lariv.users.user_detail"
)
