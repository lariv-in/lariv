package lib

import (
	"context"
	"time"
)

// Namespace is the bus namespace and httplib route owner for lariv.hr_salary.
const Namespace = "hr_salary"

// SalaryRow defines one line item inside a salary structure section.
type SalaryRow struct {
	Name         string `json:"name"`
	VariableName string `json:"variable_name"`
	Expression   string `json:"expression"`
	Currency     bool   `json:"currency"`
}

// SalarySection groups ordered SalaryRow items under a section heading.
type SalarySection struct {
	SectionName string      `json:"section_name"`
	Rows        []SalaryRow `json:"rows"`
}

// EvaluatedRow holds a SalaryRow alongside its computed value (or error if invalid).
type EvaluatedRow struct {
	SalaryRow
	Value float64 `json:"value"`
	Error string  `json:"error,omitempty"`
}

// EvaluatedSection holds a SalarySection with evaluated rows.
type EvaluatedSection struct {
	SectionName string         `json:"section_name"`
	Rows        []EvaluatedRow `json:"rows"`
}

// EvaluatedSalary holds basic_salary, evaluated table sections, and derived hourly/daily rates.
type EvaluatedSalary struct {
	BasicSalary       float64            `json:"basic_salary"`
	Sections          []EvaluatedSection `json:"sections"`
	HourlySalary      float64            `json:"hourly_salary"`
	HourlySalarySet   bool               `json:"hourly_salary_set"`
	HourlySalaryError string             `json:"hourly_salary_error,omitempty"`
	DailySalary       float64            `json:"daily_salary"`
	DailySalarySet    bool               `json:"daily_salary_set"`
	DailySalaryError  string             `json:"daily_salary_error,omitempty"`
}

// SalaryInput groups basic_salary, gender, the salary structure, and its companion hourly/daily expressions.
type SalaryInput struct {
	BasicSalary     float64
	Gender          string
	SalaryStructure []SalarySection
	HourlySalary    string
	DailySalary     string
}

// EmployeeSalary represents a row in hr_salary.hr_salary_structures joined with hr.hr_employees.
type EmployeeSalary struct {
	ID              int64
	CreatedAt       *time.Time
	UpdatedAt       *time.Time
	EmployeeID      int64
	EmployeeCode    string
	EmployeeName    string
	Gender          string
	BasicSalary     float64
	SalaryStructure []SalarySection
	HourlySalary    string
	DailySalary     string
}

// Preferences holds the singleton hr_salary.hr_salary_preferences row (id=1).
type Preferences struct {
	DefaultSalaryStructure []SalarySection
	DefaultHourlySalary    string
	DefaultDailySalary     string
}

// Salary service types published under "hr_salary", "services", *.
type (
	GetEmployeeSalaryFunc      = func(ctx context.Context, employeeID int64) (EmployeeSalary, bool, error)
	SearchEmployeeSalariesFunc = func(ctx context.Context, query string, limit int) ([]EmployeeSalary, error)
	SaveEmployeeSalaryFunc     = func(ctx context.Context, employeeID int64, input SalaryInput) (EmployeeSalary, error)
	DeleteEmployeeSalaryFunc   = func(ctx context.Context, employeeID int64) error
	EvaluateSalaryFunc         = func(input SalaryInput) (EvaluatedSalary, error)
	GetSalaryPreferencesFunc   = func(ctx context.Context) (Preferences, error)
	SaveSalaryPreferencesFunc  = func(ctx context.Context, input SalaryInput) error
)
