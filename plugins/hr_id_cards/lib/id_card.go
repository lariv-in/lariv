package lib

import (
	"context"
	_ "embed"
	"errors"
	"strings"
	"time"

	paseto "aidanwoods.dev/go-paseto"
	"github.com/lariv-in/lariv/core"
	filesystem "github.com/lariv-in/lariv/plugins/filesystem/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
)

// DefaultIDCardTemplate is the built-in generic portrait CR80 identity card template.
//
//go:embed templates/id_card.typ.tmpl
var DefaultIDCardTemplate string

// DefaultLayoutTemplate lays out compiled ID card SVGs in an optimal grid on A4 paper.
//
//go:embed templates/id_card_layout.typ.tmpl
var DefaultLayoutTemplate string

// idCardQRName is the filename of the generated QR code SVG asset.
const idCardQRName = "id-card-qr.svg"

const (
	// BusNamespace is the top-level bus key owned by lariv.hr_id_cards.
	BusNamespace           = "hr_id_cards"
	defaultCardTemplateKey = "default_card_template"
	defaultCardAssetsKey   = "default_card_assets"
)

// SeedBus initializes the hr_id_cards default template/asset registries on app.
func SeedBus(app *core.App) {
	if app == nil {
		return
	}
	if _, ok := app.GetItem[*map[string]any](BusNamespace, defaultCardAssetsKey); !ok {
		app.SetItem(&map[string]any{}, BusNamespace, defaultCardAssetsKey)
	}
}

// SetDefaultCardTemplate registers a default ID card Typst template on app,
// overriding DefaultIDCardTemplate when no template is configured in preferences.
func SetDefaultCardTemplate(app *core.App, tmpl string) {
	if app == nil {
		return
	}
	app.SetItem(tmpl, BusNamespace, defaultCardTemplateKey)
}

// DefaultCardTemplate returns the registered default ID card template on app, if any.
func DefaultCardTemplate(app *core.App) string {
	if app == nil {
		return ""
	}
	tmpl, _ := app.GetItem[string](BusNamespace, defaultCardTemplateKey)
	return tmpl
}

// AddDefaultCardAsset registers an asset file (e.g. a logo PNG) on app so it is
// available to the default ID card template during Typst compilation.
func AddDefaultCardAsset(app *core.App, name string, data []byte) {
	if app == nil || strings.TrimSpace(name) == "" {
		return
	}
	SeedBus(app)
	app.SetItem(data, BusNamespace, defaultCardAssetsKey, name)
}

// DefaultCardAssets returns a copy of all registered default ID card assets on app.
func DefaultCardAssets(app *core.App) map[string][]byte {
	if app == nil {
		return nil
	}
	coll, ok := app.GetItem[*map[string]any](BusNamespace, defaultCardAssetsKey)
	if !ok || coll == nil || len(*coll) == 0 {
		return nil
	}
	out := make(map[string][]byte, len(*coll))
	for k, v := range *coll {
		if b, ok := v.([]byte); ok {
			out[k] = b
		}
	}
	return out
}

// IDCardFormatHint documents the ID card template context.
const IDCardFormatHint = "Go text/template that must render valid Typst source. Leave blank to use the built-in card. " +
	"The context is one employee under PascalCase names: ID, EmployeeCode, UserId, ManagerId, Manager, Role, Name, Mobile, Email, Verified, " +
	"CreatedAt/CreatedAtDisplay, UpdatedAt/UpdatedAtDisplay, FathersName, DateOfBirth, Gender, MaritalStatus, Nationality, IsDisabled, IsDisabledLabel, " +
	"DisabilityType, PhotographVnodeId, BloodGroup, IdentificationMark, PresentAddress, PresentPinCode, PermanentAddress, PermanentPinCode, " +
	"EmergencyContactName/Relation/Mobile, PfNumber, AadharNumber, PanNumber, AadharVnodeId, PanVnodeId, PassportVnodeId, " +
	"AccountHolderName, AccountNumber, AccountIfscCode, AccountType, Qualifications, DateOfJoining, ProbationEndDate, WorkStart, WorkEnd, BaseSalary, HourlyWage, QrCode. " +
	"Text fields are empty when unset. Dates are DD/MM/YYYY and times HH:MM:SS. " +
	"Print text with `typst` in markup or `typstStr` inside a Typst string: {{ typst .Name }}. " +
	"vnodeImage turns a filesystem file id into a file name for #image: {{ vnodeImage .PhotographVnodeId }}."

// LayoutFormatHint documents the page layout Typst template.
const LayoutFormatHint = "Typst source that lays out compiled card SVGs on a sheet. Leave blank to use the built-in optimal grid layout. " +
	`Reads json("/args.json") with keys: cards (array of SVG asset filenames), card_margin (e.g. "4mm"), and page_margin (e.g. "10mm").`

// IDCardContext builds the template context for one employee. manager is the
// manager's display name and role the title of the employee's user role. qrFile
// is the name of a QR code image the caller added to the assets ("" for none).
func IDCardContext(e hr.Employee, manager, role, qrFile string) map[string]any {
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	id := func(p *int64) any {
		if p == nil {
			return ""
		}
		return *p
	}
	day := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.Format(financecommon.PDFDateFormat)
	}
	clock := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.Format("15:04:05")
	}
	stamp := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.Format(financecommon.PDFDateFormat + " 15:04:05")
	}
	code := func(s string) string { return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), " ", "_")) }
	var disabled any = ""
	disabledLabel := ""
	if e.IsDisabled != nil {
		disabled = *e.IsDisabled
		disabledLabel = "No"
		if *e.IsDisabled {
			disabledLabel = "Yes"
		}
	}
	created, updated := stamp(e.CreatedAt), stamp(e.UpdatedAt)
	return map[string]any{
		"ID": e.ID, "EmployeeCode": e.EmployeeCode, "UserId": e.UserID, "ManagerId": id(e.ManagerID),
		"Manager": manager, "Role": role,
		"Name": str(e.Name), "Mobile": str(e.Mobile), "Email": str(e.Email), "Verified": e.Verified,
		"CreatedAt": created, "CreatedAtDisplay": created, "UpdatedAt": updated, "UpdatedAtDisplay": updated,
		"FathersName": str(e.FathersName), "DateOfBirth": day(e.DateOfBirth),
		"Gender": str(e.Gender), "GenderCode": code(str(e.Gender)),
		"MaritalStatus": str(e.MaritalStatus), "MaritalStatusCode": code(str(e.MaritalStatus)),
		"Nationality": str(e.Nationality), "IsDisabled": disabled, "IsDisabledLabel": disabledLabel,
		"DisabilityType": str(e.DisabilityType), "PhotographVnodeId": id(e.PhotographVNodeID),
		"BloodGroup": str(e.BloodGroup), "IdentificationMark": str(e.IdentificationMark),
		"PresentAddress": str(e.PresentAddress), "PresentPinCode": str(e.PresentPinCode),
		"PermanentAddress": str(e.PermanentAddress), "PermanentPinCode": str(e.PermanentPinCode),
		"EmergencyContactName": str(e.EmergencyContactName), "EmergencyContactRelation": str(e.EmergencyContactRelation),
		"EmergencyContactMobile": str(e.EmergencyContactMobile),
		"PfNumber":               str(e.PFNumber), "AadharNumber": str(e.AadharNumber), "PanNumber": str(e.PANNumber),
		"AadharVnodeId": id(e.AadharVNodeID), "PanVnodeId": id(e.PANVNodeID), "PassportVnodeId": id(e.PassportVNodeID),
		"AccountHolderName": str(e.AccountHolderName), "AccountNumber": str(e.AccountNumber),
		"AccountIfscCode": str(e.AccountIFSCCode), "AccountType": str(e.AccountType), "AccountTypeCode": code(str(e.AccountType)),
		"Qualifications": str(e.Qualifications), "DateOfJoining": day(e.DateOfJoining),
		"ProbationEndDate": day(e.ProbationEndDate), "WorkStart": clock(e.WorkStart), "WorkEnd": clock(e.WorkEnd),
		"BaseSalary": str(e.BaseSalary), "HourlyWage": str(e.HourlyWage),
		"QrCode": qrFile,
	}
}

// RenderIDCard renders an ID card template (the default when tmplSrc is blank)
// and returns the Typst source plus the assets JSON the card needs: the logo and
// any image its vnodeImage calls pulled in.
func RenderIDCard(ctx context.Context, app *core.App, tmplSrc string, data map[string]any) (source, assets string, err error) {
	source, assets, _, err = RenderIDCardWithQR(ctx, app, tmplSrc, data, "")
	return source, assets, err
}

// RenderIDCardWithQR renders an ID card template and, when signingKey is non-empty,
// signs a PASETO v4.public token of the employee's identity fields so the frontend
// can render the QR code SVG into id-card-qr.svg.
func RenderIDCardWithQR(ctx context.Context, app *core.App, tmplSrc string, data map[string]any, signingKey string) (source, assets, qrToken string, err error) {
	if strings.TrimSpace(tmplSrc) == "" {
		if override := DefaultCardTemplate(app); strings.TrimSpace(override) != "" {
			tmplSrc = override
		} else {
			tmplSrc = DefaultIDCardTemplate
		}
	}
	if app != nil {
		if photoID, ok := data["PhotographVnodeId"].(int64); ok && photoID > 0 {
			if open, found := app.GetItem[filesystem.OpenNodeFunc]("filesystem", "services", "open_node"); found && open != nil {
				rc, _, _, openErr := open(ctx, photoID)
				if openErr == nil {
					rc.Close()
				} else if errors.Is(openErr, filesystem.ErrMissingBlob) {
					data["PhotographVnodeId"] = ""
				}
			}
		}
	}
	collected := &financecommon.PDFAssets{}
	for name, assetBytes := range DefaultCardAssets(app) {
		collected.Add(name, assetBytes)
	}
	if strings.TrimSpace(signingKey) != "" {
		qrToken, err = BuildIDCardPaseto(data, signingKey)
		if err != nil {
			return "", "", "", err
		}
		data["QrCode"] = idCardQRName
	}
	funcs := financecommon.PDFFuncs(financecommon.PDFFuncOptions{App: app, Ctx: ctx, Assets: collected})
	source, err = financecommon.RenderTypstTemplate("ID card", tmplSrc, data, funcs)
	if err != nil {
		return "", "", "", err
	}
	return source, collected.JSON(), qrToken, nil
}

// BuildIDCardPaseto signs a PASETO v4.public token carrying the employee's identity fields.
func BuildIDCardPaseto(data map[string]any, signingKeyBase64 string) (string, error) {
	secretKey, err := ParseSigningKeyBase64(signingKeyBase64)
	if err != nil {
		return "", err
	}
	str := func(key string) string {
		if v, ok := data[key].(string); ok {
			return v
		}
		return ""
	}
	role := str("RoleCode")
	if role == "" {
		role = str("Role")
	}
	token := paseto.NewToken()
	token.SetString("EmployeeCode", str("EmployeeCode"))
	token.SetString("Name", str("Name"))
	token.SetString("Role", role)
	token.SetString("Mobile", str("Mobile"))
	token.SetString("Email", str("Email"))
	token.SetString("Gender", str("Gender"))
	token.SetString("DateOfBirth", str("DateOfBirth"))
	return token.V4Sign(secretKey, nil), nil
}

// EffectiveLayoutTemplate returns tmplSrc if non-blank, otherwise DefaultLayoutTemplate.
func EffectiveLayoutTemplate(tmplSrc string) string {
	if strings.TrimSpace(tmplSrc) == "" {
		return DefaultLayoutTemplate
	}
	return tmplSrc
}
