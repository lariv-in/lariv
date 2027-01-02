package lib

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegisterEmbedded(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	if _, ok := reg["lariv-runtime"]; !ok {
		t.Fatal("expected lariv-runtime")
	}
	if _, ok := reg["lariv-input-text"]; !ok {
		t.Fatal("expected lariv-input-text")
	}
	if _, ok := reg["lariv-form"]; !ok {
		t.Fatal("expected lariv-form")
	}
	if len(reg) < 50 {
		t.Fatalf("registered %d components, want at least 50", len(reg))
	}
}

func TestEmbeddedRuntimeAndInputTextServed(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /web-components/{name}", Handler(reg))

	req := httptest.NewRequest(http.MethodGet, "/web-components/lariv-runtime.js", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("runtime status = %d", rec.Code)
	}
	runtimeBody, _ := io.ReadAll(rec.Body)
	if !strings.Contains(string(runtimeBody), "export async function fetchFragment") {
		t.Fatalf("runtime missing fetchFragment: %s", runtimeBody)
	}

	input := reg["lariv-input-text"]
	req = httptest.NewRequest(http.MethodGet, mustScriptPath(t, routedApp(t), input), nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("input-text status = %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != cacheControlImmutable {
		t.Fatalf("Cache-Control = %q", got)
	}
	body, _ := io.ReadAll(rec.Body)
	src := string(body)
	if !strings.Contains(src, `customElements.define("lariv-input-text"`) {
		t.Fatalf("missing define: %s", src)
	}
	if !strings.Contains(src, "<style>") {
		t.Fatal("missing style")
	}
	if !strings.Contains(src, `part="control"`) {
		t.Fatal(`missing part="control"`)
	}

	form := reg["lariv-form"]
	if !strings.Contains(form.Source, `from "./lariv-runtime.js"`) {
		t.Fatalf("form should import runtime: %s", form.Source)
	}
}

func TestShadowStyles(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}

	input := reg["lariv-input-text"].Source
	if !strings.Contains(input, "border-radius: 0.25rem") || !strings.Contains(input, "height: 2.5rem") {
		t.Fatal("lariv-input-text missing bordered control rule")
	}
	if !strings.Contains(input, `label[part="label"] { display: flex; flex-direction: column; align-items: flex-start; gap: 0.25rem; font-size: 0.875rem; font-weight: 700; padding: 0; color: inherit; }`) {
		t.Fatal("lariv-input-text label styling mismatch")
	}
	if !strings.Contains(input, `font-family: Satoshi, sans-serif`) || !strings.Contains(input, "api.fontshare.com") {
		t.Fatal("lariv-input-text missing Satoshi")
	}
	password := reg["lariv-input-password"].Source
	if !strings.Contains(password, `import { LarivInputText } from "./lariv-input-text.js"`) || !strings.Contains(password, "class LarivInputPassword extends LarivInputText") {
		t.Fatal("lariv-input-password does not extend LarivInputText")
	}
	email := reg["lariv-input-email"].Source
	if !strings.Contains(email, "class LarivInputEmail extends LarivInputText") || !strings.Contains(email, `controlType = "email"`) || !strings.Contains(email, `slottedControl = true`) {
		t.Fatal("lariv-input-email does not extend LarivInputText with slottedControl")
	}
	ternary := reg["lariv-input-ternary"].Source
	if !strings.Contains(ternary, "class LarivInputTernary extends LarivInputSelect") {
		t.Fatal("lariv-input-ternary does not extend LarivInputSelect")
	}
	fk := reg["lariv-input-foreign-key"].Source
	if !strings.Contains(fk, "class LarivInputForeignKey extends LarivInputSearchableSelect") {
		t.Fatal("lariv-input-foreign-key does not extend LarivInputSearchableSelect")
	}
	jt := reg["lariv-input-journal-template"].Source
	for _, want := range []string{
		`static formAssociated = true`,
		`lariv-input-foreign-key`,
		`lariv-input-text`,
		`customElements.define("lariv-input-journal-template"`,
	} {
		if !strings.Contains(jt, want) {
			t.Fatalf("lariv-input-journal-template missing %s", want)
		}
	}
	dropdown := reg["lariv-input-searchable-select"].Source
	if !strings.Contains(dropdown, "class LarivInputSearchableSelect extends LarivInputSelect") {
		t.Fatal("lariv-input-searchable-select does not extend LarivInputSelect")
	}
	button := reg["lariv-button"].Source
	if !strings.Contains(button, "var(--lariv-color-5)") {
		t.Fatal("lariv-button missing default color-5 border/hover priority")
	}
	if !strings.Contains(button, "var(--lariv-selection-4)") {
		t.Fatal("lariv-button missing primary priority selection fill")
	}
	if !strings.Contains(button, `[part="button"] { display: inline-flex; align-items: center; justify-content: center; gap: 0.375rem; width: 100%;`) {
		t.Fatal("lariv-button button is not full width")
	}
	submit := reg["lariv-button-submit"].Source
	if !strings.Contains(submit, "class LarivButtonSubmit extends LarivButton") {
		t.Fatal("lariv-button-submit does not extend LarivButton")
	}
	if !strings.Contains(submit, `defaultVariant = "primary"`) {
		t.Fatal("lariv-button-submit missing defaultVariant primary")
	}
	modal := reg["lariv-button-modal"].Source
	if !strings.Contains(modal, "class LarivButtonModal extends LarivButton") {
		t.Fatal("lariv-button-modal does not extend LarivButton")
	}
	if strings.Contains(modal, "defaultVariant") {
		t.Fatal("lariv-button-modal must inherit lariv-button default priorities without overriding defaultVariant")
	}
	clear := reg["lariv-button-clear"].Source
	if !strings.Contains(clear, "class LarivButtonClear extends LarivButtonSubmit") {
		t.Fatal("lariv-button-clear does not extend LarivButtonSubmit")
	}
	del := reg["lariv-button-delete"].Source
	if !strings.Contains(del, "class LarivButtonDelete extends LarivButtonPost") {
		t.Fatal("lariv-button-delete does not extend LarivButtonPost")
	}
	download := reg["lariv-button-download"].Source
	if !strings.Contains(download, "class LarivButtonDownload extends LarivButtonLink") {
		t.Fatal("lariv-button-download does not extend LarivButtonLink")
	}
	modalForm := reg["lariv-button-modal-form"].Source
	if !strings.Contains(modalForm, "class LarivButtonModalForm extends LarivButtonModal") {
		t.Fatal("lariv-button-modal-form does not extend LarivButtonModal")
	}
	deleteButton := reg["lariv-button-delete"].Source
	if !strings.Contains(deleteButton, `document.createElement("lariv-modal")`) || !strings.Contains(deleteButton, `setAttribute("confirmed", "")`) {
		t.Fatal("lariv-button-delete does not confirm before sending DELETE")
	}
	header := reg["lariv-detail-header"].Source
	for _, want := range []string{
		`import "./lariv-icon.js"`,
		`name="dots-vertical"`,
		`[part="title"]`,
		`<details part="menu">`,
		`[part="panel"]`,
		`<slot name="actions"></slot><slot></slot>`,
		`slotchange`,
		`normalizeAction`,
		`details.hidden = !hasActions`,
		`disconnectedCallback()`,
	} {
		if !strings.Contains(header, want) {
			t.Fatalf("lariv-detail-header missing %q", want)
		}
	}
	menu := reg["lariv-sidebar-menu"].Source
	if strings.Contains(menu, "margin-bottom: 0.25rem") {
		t.Fatal("lariv-sidebar-menu still has the copied input stub")
	}
}

func TestBreadcrumbsComponents(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}

	container, ok := reg["lariv-breadcrumbs"]
	if !ok {
		t.Fatal("expected lariv-breadcrumbs")
	}
	if !strings.Contains(container.Source, `customElements.define("lariv-breadcrumbs"`) {
		t.Fatal("lariv-breadcrumbs missing define")
	}
	if !strings.Contains(container.Source, `--lariv-breadcrumbs-separator: "/"`) || !strings.Contains(container.Source, `part="list"`) {
		t.Fatal("lariv-breadcrumbs does not expose a separator and list part")
	}

	item, ok := reg["lariv-breadcrumbs-item"]
	if !ok {
		t.Fatal("expected lariv-breadcrumbs-item")
	}
	if !strings.Contains(item.Source, `customElements.define("lariv-breadcrumbs-item"`) {
		t.Fatal("lariv-breadcrumbs-item missing define")
	}
	if !strings.Contains(item.Source, `:host(:first-child) [part="separator"] { display: none; }`) {
		t.Fatal("lariv-breadcrumbs-item does not hide the separator before the first item")
	}
	if !strings.Contains(item.Source, `setAttribute("aria-current", "page")`) {
		t.Fatal("lariv-breadcrumbs-item does not mark the current item")
	}
}

func TestSelectionComponents(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}

	holder, ok := reg["lariv-selection"]
	if !ok {
		t.Fatal("expected lariv-selection")
	}
	if !strings.Contains(holder.Source, `customElements.define("lariv-selection"`) {
		t.Fatal("lariv-selection missing define")
	}
	if !strings.Contains(holder.Source, `addEventListener("lariv-toggle"`) || !strings.Contains(holder.Source, `"lariv-selection-changed"`) {
		t.Fatal("lariv-selection does not listen for lariv-toggle and emit lariv-selection-changed")
	}

	action, ok := reg["lariv-selection-action"]
	if !ok {
		t.Fatal("expected lariv-selection-action")
	}
	if !strings.Contains(action.Source, "class LarivSelectionAction extends LarivButtonSubmit") {
		t.Fatal("lariv-selection-action does not extend LarivButtonSubmit")
	}
	for _, mode := range []string{`"download"`, `"modal"`, `"post"`} {
		if !strings.Contains(action.Source, mode) {
			t.Fatalf("lariv-selection-action missing mode %s", mode)
		}
	}
	if !strings.Contains(action.Source, `[part="button"] { opacity: 0.5; pointer-events: none; }`) {
		t.Fatal("lariv-selection-action does not look disabled without a selection")
	}

	errorBox := reg["lariv-container-error"].Source
	if !strings.Contains(errorBox, `getAttribute("message")`) {
		t.Fatal("lariv-container-error does not show a message attribute in its error part")
	}

	row := reg["lariv-table-row"].Source
	if strings.Contains(row, `document.querySelector("lariv-modal")`) {
		t.Fatal("lariv-table-row should only close its closest lariv-modal, not an arbitrary outer modal")
	}
	if !strings.Contains(row, `closest("button, input, select, textarea, summary, a[href]")`) {
		t.Fatal("lariv-table-row should let a[href] clicks handle their own navigation")
	}
	if !strings.Contains(row, `rowLink?.hasAttribute("data-lariv-reload")`) {
		t.Fatal("lariv-table-row should not close the modal before clicking a data-lariv-reload link")
	}
	if !strings.Contains(row, `data-context-active`) || !strings.Contains(row, `[slot="context-menu"]`) {
		t.Fatal("lariv-table-row should highlight active context-menu rows and ignore context-menu links")
	}

	table := reg["lariv-table"].Source
	if !strings.Contains(table, `if (!href && !forId) continue;`) {
		t.Fatal("lariv-table should build grid cards for selectable rows even without an href")
	}
	if !strings.Contains(table, `a.hasAttribute("data-lariv-reload")`) {
		t.Fatal("lariv-table should reload in place for data-lariv-reload links")
	}
	if !strings.Contains(table, `querySelector('[slot="search"]')`) || !strings.Contains(table, `searchMenu.hidden = true`) {
		t.Fatal("lariv-table should hide search when the table has no search field")
	}
	for _, want := range []string{
		`<dialog part="context-menu"`,
		`addEventListener("contextmenu"`,
		`new CustomEvent("lariv-row-contextmenu"`,
		`getAttribute("context-menu-href")`,
		`openContextMenu(`,
		`closeContextMenu()`,
		`slot="context-menu"`,
	} {
		if !strings.Contains(table, want) {
			t.Errorf("lariv-table missing context menu piece %s", want)
		}
	}

	fieldLink := reg["lariv-field-link"].Source
	if !strings.Contains(fieldLink, `static bodyTag = "a"`) || !strings.Contains(fieldLink, `decorateBody(`) {
		t.Fatal("lariv-field-link should render its body as an anchor")
	}

	fieldPhone := reg["lariv-field-phone"].Source
	if !strings.Contains(fieldPhone, `static bodyTag = "a"`) || !strings.Contains(fieldPhone, `tel:`) {
		t.Fatal("lariv-field-phone should render its body as a tel: anchor")
	}
}

func TestTablePersistenceInLocalStorage(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}

	table := reg["lariv-table"].Source
	for _, want := range []string{
		`export function tableStorageKey(table)`,
		`export function tableDefaultColumns(table)`,
		`getAttribute("storage-key")`,
		`getAttribute("default-columns")`,
		`lariv-table-view:${key}`,
		`lariv-table-page:${key}`,
		`lariv-table-column-widths:${storageKey}`,
		`part="resize-layer"`,
		`part="col-resizer"`,
		`part="col-resize-guide"`,
		`addEventListener("pointerdown"`,
		`addEventListener("pointermove"`,
		`setPointerCapture`,
		`dblclick`,
		`ArrowLeft`,
		`ArrowRight`,
		`localStorage.getItem(key)`,
		`localStorage.setItem(key, value)`,
		`part="page-size"`,
		`page-sizes`,
		`url.searchParams.set("page_size"`,
	} {
		if !strings.Contains(table, want) {
			t.Errorf("lariv-table missing %s", want)
		}
	}

	pagination := reg["lariv-table-pagination"].Source
	for _, want := range []string{
		`import { tableStorageKey } from "./lariv-table.js"`,
		`lariv-table-page:${key}`,
		`localStorage.setItem(key, value)`,
		`localStorage.removeItem(key)`,
		`savePage(pageKey, nextPage)`,
	} {
		if !strings.Contains(pagination, want) {
			t.Errorf("lariv-table-pagination missing %s", want)
		}
	}

	cols := reg["lariv-table-enabled-columns"].Source
	for _, want := range []string{
		`import { tableDefaultColumns, tableStorageKey } from "./lariv-table.js"`,
		`static formAssociated = true`,
		`lariv-table-columns:${key}`,
		`localStorage.getItem(key)`,
		`localStorage.setItem(key, JSON.stringify(enabled))`,
		`localStorage.removeItem(key)`,
		`this.#restore()`,
		`this.#defaultColumns(inputs)`,
		`this.#matchesDefault(enabled, inputs)`,
		`lariv-columns-changed`,
	} {
		if !strings.Contains(cols, want) {
			t.Errorf("lariv-table-enabled-columns missing %s", want)
		}
	}
}

func TestModalAndSelectInteractionGuards(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}

	modal := reg["lariv-modal"].Source
	if strings.Contains(modal, `if (e.target === dialog) dismiss();`) {
		t.Fatal("lariv-modal should not dismiss solely on e.target === dialog")
	}
	for _, want := range []string{
		`getBoundingClientRect()`,
		`dialog.addEventListener("pointerdown"`,
		`if (shouldDismiss) dismiss();`,
	} {
		if !strings.Contains(modal, want) {
			t.Errorf("lariv-modal missing %s", want)
		}
	}

	sel := reg["lariv-input-select"].Source
	for _, want := range []string{
		`button.addEventListener("mousedown"`,
		`e.preventDefault();`,
		`button.addEventListener("click"`,
		`e.stopPropagation();`,
		`this.#choose(choice);`,
		`e.key === "Escape" && isOpen`,
	} {
		if !strings.Contains(sel, want) {
			t.Errorf("lariv-input-select missing %s", want)
		}
	}
}

func TestManyToManySelectedLinesTable(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}

	m2m := reg["lariv-input-many-to-many"].Source
	for _, want := range []string{
		`"table-href"`,
		`"create-href"`,
		`method: "QUERY"`,
		`addEventListener("lariv-table-navigate"`,
		`e.preventDefault();`,
		`[data-m2m-remove]`,
		`part="chip"`, // the chip rendering stays as the fallback without table-href
		`getAttribute("displays")`,
	} {
		if !strings.Contains(m2m, want) {
			t.Errorf("lariv-input-many-to-many missing %s", want)
		}
	}

	fieldM2m := reg["lariv-field-many-to-many"].Source
	for _, want := range []string{
		`"table-href"`,
		`"create-href"`,
		`"readonly"`,
		`data-lariv-sort`,
		`lariv-table-enabled-columns`,
		`addEventListener("lariv-table-navigate"`,
	} {
		if !strings.Contains(fieldM2m, want) {
			t.Errorf("lariv-field-many-to-many missing %s", want)
		}
	}

	table := reg["lariv-table"].Source
	for _, want := range []string{
		`new CustomEvent("lariv-table-navigate"`,
		`if (!this.dispatchEvent(navigate)) return;`,
		`export function tableFromFragment`,
		`hasAttribute("managed")`,
	} {
		if !strings.Contains(table, want) {
			t.Errorf("lariv-table missing %s", want)
		}
	}

	if row := reg["lariv-table-row"].Source; !strings.Contains(row, `this.hasAttribute("static")`) {
		t.Error("lariv-table-row does not ignore clicks on a static row")
	}
}

func TestMapComponentsShareOneBase(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	for _, tag := range []string{"lariv-map-display", "lariv-input-location"} {
		c, ok := reg[tag]
		if !ok {
			t.Fatalf("expected %s", tag)
		}
		if !strings.Contains(c.Source, `from "./lariv-map-base.js"`) {
			t.Fatalf("%s must extend the shared map base", tag)
		}
		if !strings.Contains(c.Source, `customElements.define("`+tag+`"`) {
			t.Fatalf("%s must define its element", tag)
		}
	}
	base, ok := reg["lariv-map-base"]
	if !ok {
		t.Fatal("expected lariv-map-base")
	}
	for _, want := range []string{"disconnectedCallback", "map.remove()", "ResizeObserver", "disconnect()"} {
		if !strings.Contains(base.Source, want) {
			t.Fatalf("map base lifecycle missing %q", want)
		}
	}
}

func TestFormsCollectMultiFieldComponents(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	for _, tag := range []string{"lariv-form", "lariv-form-listen-boosted-post"} {
		if !strings.Contains(reg[tag].Source, "formEntries") {
			t.Fatalf("%s must collect formEntries from multi-field components", tag)
		}
	}
	if !strings.Contains(reg["lariv-input-location"].Source, "formEntries()") {
		t.Fatal("lariv-input-location must provide formEntries")
	}
}

func TestFieldDecimalOptions(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	dec, ok := reg["lariv-field-decimal"]
	if !ok {
		t.Fatal("expected lariv-field-decimal")
	}
	for _, want := range []string{
		`import { LarivFieldText } from "./lariv-field-text.js"`,
		`Intl.NumberFormat`,
		`customElements.define("lariv-field-decimal"`,
		`locale-matcher`,
		`numbering-system`,
		`currency-display`,
		`currency-sign`,
		`unit-display`,
		`minimum-integer-digits`,
		`minimum-fraction-digits`,
		`maximum-fraction-digits`,
		`minimum-significant-digits`,
		`maximum-significant-digits`,
		`rounding-priority`,
		`rounding-mode`,
		`rounding-increment`,
		`trailing-zero-display`,
		`compact-display`,
		`use-grouping`,
		`sign-display`,
	} {
		if !strings.Contains(dec.Source, want) {
			t.Errorf("lariv-field-decimal missing %q", want)
		}
	}
}

func TestPasswordToggleButton(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}

	password := reg["lariv-input-password"].Source
	for _, want := range []string{
		`part="row"`,
		`part="toggle"`,
		`name="eye"`,
		`"eye-off"`,
		`::-ms-reveal`,
	} {
		if !strings.Contains(password, want) {
			t.Fatalf("lariv-input-password missing %q", want)
		}
	}
}

func TestJsonListComponent(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}

	c, ok := reg["lariv-json-list"]
	if !ok {
		t.Fatal("expected lariv-json-list")
	}
	for _, want := range []string{
		`static formAssociated = true`,
		`customElements.define("lariv-json-list"`,
		`radial-gradient(`,
		`align-self: stretch`,
		`row.draggable = true`,
		`addEventListener("dragstart"`,
		`addEventListener("dragover"`,
		`addEventListener("dragend"`,
		`JSON.stringify(this.items)`,
	} {
		if !strings.Contains(c.Source, want) {
			t.Fatalf("lariv-json-list missing %q", want)
		}
	}
}

func TestJsonObjectComponent(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}

	c, ok := reg["lariv-json-object"]
	if !ok {
		t.Fatal("expected lariv-json-object")
	}
	for _, want := range []string{
		`static formAssociated = true`,
		`customElements.define("lariv-json-object"`,
		`JSON.stringify(this.object)`,
		`el.localName === "lariv-json-list"`,
		`el.localName === "lariv-json-object"`,
	} {
		if !strings.Contains(c.Source, want) {
			t.Fatalf("lariv-json-object missing %q", want)
		}
	}
}

func TestWindowPanesComponent(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}

	c, ok := reg["lariv-window-panes"]
	if !ok {
		t.Fatal("expected lariv-window-panes")
	}
	for _, want := range []string{
		`customElements.define("lariv-window-panes"`,
		`[part="header"]`,
		`[part="panes"]`,
		`[part="resizer"]`,
		`localStorage.getItem(this.#storageKey())`,
		`localStorage.setItem(`,
		`localStorage.removeItem(this.#storageKey())`,
		`touch-action: none`,
		`addEventListener("pointermove"`,
		`addEventListener("pointerdown"`,
		`setPointerCapture`,
	} {
		if !strings.Contains(c.Source, want) {
			t.Fatalf("lariv-window-panes missing %q", want)
		}
	}
}

func TestCalendarComponent(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}

	c, ok := reg["lariv-calendar"]
	if !ok {
		t.Fatal("expected lariv-calendar")
	}
	if _, ok := reg["lariv-calendarjs"]; !ok {
		t.Fatal("expected bundled lariv-calendarjs")
	}
	for _, want := range []string{
		`import { Calendar, Helpers } from "./lariv-calendarjs.js"`,
		`import { fetchFragment, navigateTo } from "./lariv-runtime.js"`,
		`#loadMonth(`,
		`history.pushState(`,
		`static observedAttributes = ["month", "prev-href", "next-href", "today", "week-start", "events", "legend"]`,
		`customElements.define("lariv-calendar"`,
		`Calendar(this.#mount, opts)`,
		`calendarjsStyleURL()`,
		`lm-dark-mode`,
		`summarySlot.setAttribute("name", "summary")`,
		`lariv-calendar-change`,
	} {
		if !strings.Contains(c.Source, want) {
			t.Fatalf("lariv-calendar missing %q", want)
		}
	}
}

func TestCalendarInputsUseCalendarJSBase(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}

	base, ok := reg["lariv-input-calendar-base"]
	if !ok {
		t.Fatal("expected lariv-input-calendar-base")
	}
	for _, want := range []string{
		`import { Calendar } from "./lariv-calendarjs.js"`,
		`static formAssociated = true`,
		`normalizeCalendarInputValue`,
		`Calendar(this.#mount, opts)`,
		`calendarjsStyleURL()`,
		`lm-dark-mode`,
		`setView("months")`,
		`mode === "month"`,
	} {
		if !strings.Contains(base.Source, want) {
			t.Fatalf("lariv-input-calendar-base missing %q", want)
		}
	}

	cases := map[string]string{
		"lariv-input-date":     `static mode = "date"`,
		"lariv-input-datetime": `static mode = "datetime"`,
		"lariv-input-time":     `static mode = "time"`,
		"lariv-input-month":    `static mode = "month"`,
	}
	for tag, wantMode := range cases {
		c, ok := reg[tag]
		if !ok {
			t.Fatalf("expected %s", tag)
		}
		if !strings.Contains(c.Source, `from "./lariv-input-calendar-base.js"`) ||
			!strings.Contains(c.Source, `extends LarivInputCalendarBase`) ||
			!strings.Contains(c.Source, wantMode) ||
			!strings.Contains(c.Source, `customElements.define("`+tag+`"`) {
			t.Fatalf("%s does not properly extend LarivInputCalendarBase (%s): %s", tag, wantMode, c.Source)
		}
	}
}

func TestEnvironmentComponentsRegistered(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	env, ok := reg["lariv-environment"]
	if !ok {
		t.Fatal("expected lariv-environment")
	}
	for _, want := range []string{
		`export function readEnvironmentCookie()`,
		`export function writeEnvironmentCookie(env)`,
		`export function setEnvironmentValues(patch)`,
		`lariv-environment-changed`,
		`customElements.define("lariv-environment"`,
	} {
		if !strings.Contains(env.Source, want) {
			t.Fatalf("lariv-environment missing %q", want)
		}
	}
	period, ok := reg["lariv-environment-period"]
	if !ok {
		t.Fatal("expected lariv-environment-period")
	}
	for _, want := range []string{
		`from "./lariv-environment.js"`,
		`import "./lariv-input-month.js"`,
		`import "./lariv-input-select.js"`,
		`customElements.define("lariv-environment-period"`,
		`calendar_quarter`,
		`financial_quarter`,
		`financial_year`,
		`calendar_year`,
	} {
		if !strings.Contains(period.Source, want) {
			t.Fatalf("lariv-environment-period missing %q", want)
		}
	}
}
