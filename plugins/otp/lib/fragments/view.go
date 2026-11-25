package fragments

// Form carries the values and validation messages for one form. Errors[""] is the
// form-level message. Nil maps read as empty.
type Form struct {
	Values map[string]string
	Errors map[string]string
}

// Value returns the submitted or prefilled value for name.
func (f Form) Value(name string) string {
	return f.Values[name]
}

// Error returns the validation message for name.
func (f Form) Error(name string) string {
	return f.Errors[name]
}
