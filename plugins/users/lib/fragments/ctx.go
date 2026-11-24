package fragments

import "context"

type (
	slotKey  struct{}
	fieldKey struct{}
	optKey   struct{}
	menuKey  struct{}
	errKey   struct{}
	hideKey  struct{}
	miniKey  struct{}
	dispKey  struct{}
	rowKey   struct{}
	sortKey  struct{}
)

// SlotFrom returns the slot overlay, or "" when unset.
func SlotFrom(ctx context.Context) string {
	slot, _ := ctx.Value(slotKey{}).(string)
	return slot
}

// WithSlot returns a child context whose root element should use slot.
func WithSlot(ctx context.Context, slot string) context.Context {
	return context.WithValue(ctx, slotKey{}, slot)
}

// FieldFrom returns the field overlay.
func FieldFrom(ctx context.Context) Field {
	field, _ := ctx.Value(fieldKey{}).(Field)
	return field
}

// WithField returns a child context carrying field.
func WithField(ctx context.Context, field Field) context.Context {
	return context.WithValue(ctx, fieldKey{}, field)
}

// OptionFrom returns the option overlay.
func OptionFrom(ctx context.Context) Option {
	option, _ := ctx.Value(optKey{}).(Option)
	return option
}

// WithOption returns a child context carrying option.
func WithOption(ctx context.Context, option Option) context.Context {
	return context.WithValue(ctx, optKey{}, option)
}

// MenuFrom returns the menu item overlay.
func MenuFrom(ctx context.Context) MenuItemData {
	item, _ := ctx.Value(menuKey{}).(MenuItemData)
	return item
}

// WithMenu returns a child context carrying item.
func WithMenu(ctx context.Context, item MenuItemData) context.Context {
	return context.WithValue(ctx, menuKey{}, item)
}

// ErrorFrom returns the error-text overlay.
func ErrorFrom(ctx context.Context) string {
	msg, _ := ctx.Value(errKey{}).(string)
	return msg
}

// WithError returns a child context carrying msg.
func WithError(ctx context.Context, msg string) context.Context {
	return context.WithValue(ctx, errKey{}, msg)
}

// HiddenFrom returns the hidden-field overlay.
func HiddenFrom(ctx context.Context) Hidden {
	field, _ := ctx.Value(hideKey{}).(Hidden)
	return field
}

// WithHidden returns a child context carrying field.
func WithHidden(ctx context.Context, field Hidden) context.Context {
	return context.WithValue(ctx, hideKey{}, field)
}

// MiniFrom returns the mini-form overlay.
func MiniFrom(ctx context.Context) Mini {
	form, _ := ctx.Value(miniKey{}).(Mini)
	return form
}

// WithMini returns a child context carrying form.
func WithMini(ctx context.Context, form Mini) context.Context {
	return context.WithValue(ctx, miniKey{}, form)
}

// DisplayFrom returns the display-field overlay.
func DisplayFrom(ctx context.Context) Display {
	field, _ := ctx.Value(dispKey{}).(Display)
	return field
}

// WithDisplay returns a child context carrying field.
func WithDisplay(ctx context.Context, field Display) context.Context {
	return context.WithValue(ctx, dispKey{}, field)
}

// RowFrom returns the table-row overlay.
func RowFrom(ctx context.Context) Row {
	row, _ := ctx.Value(rowKey{}).(Row)
	return row
}

// WithRow returns a child context carrying row.
func WithRow(ctx context.Context, row Row) context.Context {
	return context.WithValue(ctx, rowKey{}, row)
}

// SortFrom returns the sort-column overlay.
func SortFrom(ctx context.Context) string {
	label, _ := ctx.Value(sortKey{}).(string)
	return label
}

// WithSort returns a child context carrying the sort column label.
func WithSort(ctx context.Context, label string) context.Context {
	return context.WithValue(ctx, sortKey{}, label)
}
