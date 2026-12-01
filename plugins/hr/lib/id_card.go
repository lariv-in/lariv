package lib

import (
	"context"
	_ "embed"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
)

// DefaultIDCardTemplate is the KDS and Tagore portrait identity card: the Rust
// example card converted to text/template syntax.
//
//go:embed templates/id_card.typ.tmpl
var DefaultIDCardTemplate string

// idCardLogoName is the file the default card loads with #image(...).
const idCardLogoName = "kds-tagore-logo.png"

//go:embed templates/kds-tagore-logo.png
var idCardLogo []byte

// IDCardFormatHint documents the ID card template context.
const IDCardFormatHint = "Go text/template that must render valid Typst source. Leave blank to use the built-in card. " +
	"The context is one employee under PascalCase names: ID, EmployeeCode, UserId, ManagerId, Manager, Role, Name, Mobile, Email, Verified, " +
	"CreatedAt/CreatedAtDisplay, UpdatedAt/UpdatedAtDisplay, FathersName, DateOfBirth, Gender, MaritalStatus, Nationality, IsDisabled, IsDisabledLabel, " +
	"DisabilityType, PhotographVnodeId, BloodGroup, IdentificationMark, PresentAddress, PresentPinCode, PermanentAddress, PermanentPinCode, " +
	"EmergencyContactName/Relation/Mobile, PfNumber, AadharNumber, PanNumber, AadharVnodeId, PanVnodeId, PassportVnodeId, " +
	"AccountHolderName, AccountNumber, AccountIfscCode, AccountType, Qualifications, DateOfJoining, ProbationEndDate, WorkStart, WorkEnd, BaseSalary, HourlyWage, QrCode. " +
	"Text fields are empty when unset. Dates are DD/MM/YYYY and times HH:MM:SS. " +
	"Print text with `typst` in markup or `typstStr` inside a Typst string: {{ typst .Name }}. " +
	"vnodeImage turns a filesystem file id into a file name for #image: {{ vnodeImage .PhotographVnodeId }}. " +
	"A card saved by the Rust version ({% ... %}) is converted with scripts/jinja_to_gotemplate.py."

// IDCardContext builds the template context for one employee. manager is the
// manager's display name and role the title of the employee's user role. qrFile
// is the name of a QR code image the caller added to the assets ("" for none).
func IDCardContext(e Employee, manager, role, qrFile string) map[string]any {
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
// any image its vnodeImage calls pulled in. It is not wired to a route yet.
func RenderIDCard(ctx context.Context, app *core.App, tmplSrc string, data map[string]any) (source, assets string, err error) {
	if strings.TrimSpace(tmplSrc) == "" {
		tmplSrc = DefaultIDCardTemplate
	}
	collected := &financecommon.PDFAssets{}
	collected.Add(idCardLogoName, idCardLogo)
	funcs := financecommon.PDFFuncs(financecommon.PDFFuncOptions{App: app, Ctx: ctx, Assets: collected})
	source, err = financecommon.RenderTypstTemplate("ID card", tmplSrc, data, funcs)
	if err != nil {
		return "", "", err
	}
	return source, collected.JSON(), nil
}
