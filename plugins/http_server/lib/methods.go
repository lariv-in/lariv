package lib

// Common HTTP methods.
//
// Unless otherwise noted, these are defined in RFC 7231 section 4.3.
// MethodQuery is included here because this module is on Go 1.27, whose
// net/http package does not export it yet. Go 1.28 adds it for RFC 10008.
const (
	MethodGet     = "GET"
	MethodHead    = "HEAD"
	MethodPost    = "POST"
	MethodPut     = "PUT"
	MethodPatch   = "PATCH" // RFC 5789
	MethodDelete  = "DELETE"
	MethodConnect = "CONNECT"
	MethodOptions = "OPTIONS"
	MethodTrace   = "TRACE"
	MethodQuery   = "QUERY" // RFC 10008
)
