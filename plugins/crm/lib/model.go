package lib

import (
	"errors"
	"fmt"
	"time"

	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// LeadSource values stored in crm.leads.source.
const (
	LeadSourceWebForm      = "web_form"
	LeadSourceColdOutreach = "cold_outreach"
	LeadSourceScrapeList   = "scrape_list"
	LeadSourceReferral     = "referral"
	LeadSourceOther        = "other"
)

// LeadSourceChoice pairs a persisted lead source value with its display label.
type LeadSourceChoice struct {
	Value string
	Label string
}

// LeadSourceChoices lists all valid lead sources in display order.
var LeadSourceChoices = []LeadSourceChoice{
	{Value: LeadSourceWebForm, Label: "Web form"},
	{Value: LeadSourceColdOutreach, Label: "Cold outreach"},
	{Value: LeadSourceScrapeList, Label: "Scrape list"},
	{Value: LeadSourceReferral, Label: "Referral"},
	{Value: LeadSourceOther, Label: "Other"},
}

// ParseLeadSource validates and normalizes a lead source string.
// Empty strings return ("", true); unknown non-empty values return ("", false).
func ParseLeadSource(raw string) (string, bool) {
	if raw == "" {
		return "", true
	}
	for _, c := range LeadSourceChoices {
		if c.Value == raw {
			return c.Value, true
		}
	}
	return "", false
}

// LeadSourceLabel returns the human-readable label for a lead source value.
func LeadSourceLabel(raw string) string {
	for _, c := range LeadSourceChoices {
		if c.Value == raw {
			return c.Label
		}
	}
	return ""
}

// Lead status constants.
const (
	LeadStatusActive    = "active"
	LeadStatusConverted = "converted"
	LeadStatusFailed    = "failed"
)

// Lead is one row of crm.leads.
type Lead struct {
	ID                 int64
	CreatedAt          *time.Time
	UpdatedAt          *time.Time
	TransactingPartyID int64
	Source             *string
	Notes              *string
	AssignedToID       *int64
	OrderExpectedDate  *time.Time
}

// LeadRecord pairs a Lead with its lifecycle status, tag IDs/models, and resolved party/user fields.
type LeadRecord struct {
	Lead
	Status               string
	ConvertedID          int64
	ConvertedAt          *time.Time
	FailedID             int64
	FailedAt             *time.Time
	FailedReason         string
	DisplayName          string
	TransactingPartyHref string
	CompanyID            int64
	CompanyName          string
	Email                string
	AssignedToName       string
	TagIDs               []int64
	Tags                 []LeadTag
}

// LeadWrite carries validated fields for creating or updating a lead.
// On update, TagIDs are synced only when ReplaceTags is true.
type LeadWrite struct {
	TransactingPartyID int64
	Source             *string
	Notes              *string
	AssignedToID       *int64
	OrderExpectedDate  *time.Time
	TagIDs             []int64
	ReplaceTags        bool
}

// ConvertedLead is one row of crm.converted_leads.
type ConvertedLead struct {
	ID                 int64
	CreatedAt          *time.Time
	LeadID             int64
	ConvertedAt        time.Time
	TransactingPartyID int64
}

// FailedLead is one row of crm.failed_leads.
type FailedLead struct {
	ID                 int64
	CreatedAt          *time.Time
	LeadID             int64
	FailedAt           time.Time
	Reason             *string
	TransactingPartyID int64
}

// LeadTag is one row of crm.lead_tags.
type LeadTag struct {
	ID        int64
	CreatedAt *time.Time
	UpdatedAt *time.Time
	Name      string
	Color     string
}

// LeadUpdate is one row of crm.lead_updates.
type LeadUpdate struct {
	ID          int64
	CreatedAt   *time.Time
	UpdatedAt   *time.Time
	LeadID      int64
	CreatedByID int64
	Datetime    time.Time
	Description string
}

// LeadUpdateWrite carries validated fields for creating or updating a lead update.
type LeadUpdateWrite struct {
	LeadID      int64
	CreatedByID int64
	Datetime    time.Time
	Description string
}

// LeadTimeline is one row of crm.lead_timelines.
type LeadTimeline struct {
	ID        int64
	CreatedAt time.Time
	Content   string
	LeadID    int64
}

// ValidationError marks user-correctable input failures (HTTP 422).
type ValidationError struct {
	Message string
}

// Error returns the validation failure message.
func (e ValidationError) Error() string { return e.Message }

// NotFoundError marks missing records (HTTP 404).
type NotFoundError struct {
	Message string
}

// Error returns the not-found failure message.
func (e NotFoundError) Error() string { return e.Message }

// ConflictError marks state/uniqueness conflicts (HTTP 422 in statusFor).
type ConflictError struct {
	Message string
}

// Error returns the conflict failure message.
func (e ConflictError) Error() string { return e.Message }

func modelFromBus(app *core.App, key string) (*pgdb.Model, error) {
	model, ok := app.GetItem[*pgdb.Model]("models", "lariv", key)
	if !ok || model == nil {
		return nil, fmt.Errorf("crm model %q not found", key)
	}
	return model, nil
}

// LeadModel returns the pgdb.Model registered at models.lariv.lead.
func LeadModel(app *core.App) (*pgdb.Model, error) { return modelFromBus(app, "lead") }

// LeadTagModel returns the pgdb.Model registered at models.lariv.lead_tag.
func LeadTagModel(app *core.App) (*pgdb.Model, error) { return modelFromBus(app, "lead_tag") }

// LeadUpdateModel returns the pgdb.Model registered at models.lariv.lead_update.
func LeadUpdateModel(app *core.App) (*pgdb.Model, error) { return modelFromBus(app, "lead_update") }

func installModels(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}

	app.SetItem(&pgdb.Model{
		Schema:             "crm",
		Table:              "leads",
		DefaultSearchField: "notes",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[int64]{Column: "transacting_party_id", Required: true},
			&pgdb.Field[*string]{Column: "source"},
			&pgdb.Field[*string]{Column: "notes"},
			&pgdb.Field[*int64]{Column: "assigned_to_id"},
			&pgdb.Field[*time.Time]{Column: "order_expected_date"},
		},
	}, "models", "lariv", "lead")

	app.SetItem(&pgdb.Model{
		Schema:             "crm",
		Table:              "converted_leads",
		DefaultSearchField: "lead_id",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[int64]{Column: "lead_id", Required: true},
			&pgdb.Field[time.Time]{Column: "converted_at", Required: true},
			&pgdb.Field[int64]{Column: "transacting_party_id", Required: true},
		},
	}, "models", "lariv", "converted_lead")

	app.SetItem(&pgdb.Model{
		Schema:             "crm",
		Table:              "failed_leads",
		DefaultSearchField: "reason",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[int64]{Column: "lead_id", Required: true},
			&pgdb.Field[time.Time]{Column: "failed_at", Required: true},
			&pgdb.Field[*string]{Column: "reason"},
			&pgdb.Field[int64]{Column: "transacting_party_id", Required: true},
		},
	}, "models", "lariv", "failed_lead")

	app.SetItem(&pgdb.Model{
		Schema:             "crm",
		Table:              "lead_tags",
		DefaultSearchField: "name",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[string]{Column: "name", Required: true},
			&pgdb.Field[string]{Column: "color", Required: true},
		},
	}, "models", "lariv", "lead_tag")

	app.SetItem(&pgdb.Model{
		Schema:             "crm",
		Table:              "lead_updates",
		DefaultSearchField: "description",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[*time.Time]{Column: "created_at"},
			&pgdb.Field[*time.Time]{Column: "updated_at"},
			&pgdb.Field[int64]{Column: "lead_id", Required: true},
			&pgdb.Field[int64]{Column: "created_by_id", Required: true},
			&pgdb.Field[time.Time]{Column: "datetime", Required: true},
			&pgdb.Field[string]{Column: "description", Required: true},
		},
	}, "models", "lariv", "lead_update")

	app.SetItem(&pgdb.Model{
		Schema:             "crm",
		Table:              "lead_timelines",
		DefaultSearchField: "content",
		Fields: []pgdb.ModelField{
			&pgdb.Field[int64]{Column: "id", Required: true, HasDef: true},
			&pgdb.Field[time.Time]{Column: "created_at", Required: true},
			&pgdb.Field[string]{Column: "content", Required: true},
			&pgdb.Field[int64]{Column: "lead_id", Required: true},
		},
	}, "models", "lariv", "lead_timeline")

	return nil
}
