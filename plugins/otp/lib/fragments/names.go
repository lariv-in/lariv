package fragments

// Fragment names registered by the otp plugin on the html_frags registry.
const (
	FragCard         = "lariv.otp.card"
	FragDocument     = "lariv.otp.document"
	FragNav          = "lariv.otp.nav"
	FragForgot       = "lariv.otp.forgot"
	FragPhoneRequest = "lariv.otp.phone_request"
	FragEmailRequest = "lariv.otp.email_request"
	FragVerify       = "lariv.otp.verify"
	FragPreferences  = "lariv.otp.preferences"
	FragLoginLink    = "lariv.otp.login_link"
	FragForbidden    = "lariv.otp.forbidden"
	FragSidebar      = "lariv.otp.sidebar"
)

// Users fragments reused as page chrome. They are referenced by name only.
const (
	UsersTopbar = "lariv.users.topbar"
)
