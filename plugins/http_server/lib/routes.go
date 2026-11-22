package lib

import "fmt"

type Route struct {
	Method string
	Path   string
}

func (r *Route) String() string {
	return fmt.Sprintf("%s %s", r.Method, r.Path)
}
