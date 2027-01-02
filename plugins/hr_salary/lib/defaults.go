package lib

import "encoding/json"

// DefaultKTPLSalaryStructure returns a fresh copy of the seeded KTPL default
// salary structure. basic_salary is supplied from hr_salary.hr_salary_structures
// and gender is supplied from hr.hr_employees.
func DefaultKTPLSalaryStructure() []SalarySection {
	return []SalarySection{
		{
			SectionName: "Statutory Rates",
			Rows: []SalaryRow{
				{Name: "Allowance Rate", VariableName: "allowance_rate", Expression: "0.8", Currency: false},
				{Name: "PF Rate", VariableName: "pf_rate", Expression: "0.12", Currency: false},
				{Name: "EDLI Rate", VariableName: "edli_rate", Expression: "0.005", Currency: false},
				{Name: "PF Admin Rate", VariableName: "pf_admin_rate", Expression: "0.005", Currency: false},
				{Name: "EPS Rate", VariableName: "eps_rate", Expression: "0.0833", Currency: false},
				{Name: "PF Wage Ceiling", VariableName: "pf_wage_ceiling", Expression: "15000", Currency: true},
				{Name: "ESI Wage Ceiling", VariableName: "esi_wage_ceiling", Expression: "21000", Currency: true},
				{Name: "ESI Employee Rate", VariableName: "esi_employee_rate", Expression: "0.0075", Currency: false},
				{Name: "ESI Employer Rate", VariableName: "esi_employer_rate", Expression: "0.0325", Currency: false},
			},
		},
		{
			SectionName: "A. Gross Salary",
			Rows: []SalaryRow{
				{Name: "Rent, Transport and Other Allowances", VariableName: "allowances", Expression: "round(basic_salary * allowance_rate)", Currency: true},
				{Name: "Total Gross Salary (A)", VariableName: "gross", Expression: "basic_salary + allowances", Currency: true},
				{Name: "Annual Gross Salary (A)", VariableName: "gross_annual", Expression: "gross * 12", Currency: true},
			},
		},
		{
			SectionName: "Wage Base & Statutory Flags",
			Rows: []SalaryRow{
				{Name: "Code on Wages Base", VariableName: "wages", Expression: "max(basic_salary, gross / 2)", Currency: true},
				{Name: "Basic >= 50% of Gross (0/1)", VariableName: "wages_ok", Expression: "basic_salary >= gross / 2 ? 1 : 0", Currency: false},
				{Name: "PF Wage Base", VariableName: "pf_wage", Expression: "wages", Currency: true},
				{Name: "ESI Applicable (0/1)", VariableName: "esi_applicable", Expression: "gross <= esi_wage_ceiling ? 1 : 0", Currency: false},
			},
		},
		{
			SectionName: "B. Employer Statutory Contributions",
			Rows: []SalaryRow{
				{Name: "Employer Provident Fund", VariableName: "er_pf", Expression: "round(pf_wage * pf_rate)", Currency: true},
				{Name: "EPS Share (of Employer PF)", VariableName: "eps", Expression: "round(min(pf_wage, pf_wage_ceiling) * eps_rate)", Currency: true},
				{Name: "EPF Account Share (of Employer PF)", VariableName: "er_epf_diff", Expression: "er_pf - eps", Currency: true},
				{Name: "EDLI", VariableName: "er_edli", Expression: "round(pf_wage * edli_rate)", Currency: true},
				{Name: "PF Administration Charges", VariableName: "er_admin", Expression: "round(pf_wage * pf_admin_rate)", Currency: true},
				{Name: "Employer ESI", VariableName: "er_esi", Expression: "esi_applicable == 1 ? ceil(gross * esi_employer_rate) : 0", Currency: true},
				{Name: "Total Employer Contributions (B)", VariableName: "er_statutory", Expression: "er_pf + er_edli + er_admin + er_esi", Currency: true},
				{Name: "Annual Employer Contributions (B)", VariableName: "er_statutory_annual", Expression: "er_statutory * 12", Currency: true},
			},
		},
		{
			SectionName: "C. Annual Components",
			Rows: []SalaryRow{
				{Name: "Total Annual Components (C)", VariableName: "annual_total", Expression: "0", Currency: true},
			},
		},
		{
			SectionName: "Cost to Company",
			Rows: []SalaryRow{
				{Name: "Monthly CTC", VariableName: "ctc_month", Expression: "gross + er_statutory", Currency: true},
				{Name: "Annual CTC", VariableName: "ctc_year", Expression: "ctc_month * 12 + annual_total", Currency: true},
			},
		},
		{
			SectionName: "Indicative Monthly Deductions",
			Rows: []SalaryRow{
				{Name: "Employee Provident Fund", VariableName: "ee_pf", Expression: "round(pf_wage * pf_rate)", Currency: true},
				{Name: "Employee ESI", VariableName: "ee_esi", Expression: "esi_applicable == 1 ? ceil(gross * esi_employee_rate) : 0", Currency: true},
				{Name: "Professional Tax (Normal Month)", VariableName: "pt", Expression: `gender == "female" ? (gross <= 25000 ? 0 : 200) : (gross <= 7500 ? 0 : (gross <= 10000 ? 175 : 200))`, Currency: true},
				{Name: "Professional Tax (February)", VariableName: "pt_feb", Expression: `gender == "female" ? (gross <= 25000 ? 0 : 300) : (gross <= 7500 ? 0 : (gross <= 10000 ? 175 : 300))`, Currency: true},
				{Name: "Professional Tax (Annual)", VariableName: "pt_year", Expression: "pt * 11 + pt_feb", Currency: true},
				{Name: "Estimated Net Monthly Salary Before Tax", VariableName: "net_monthly", Expression: "gross - ee_pf - ee_esi - pt", Currency: true},
			},
		},
	}
}

// DefaultKTPLSalaryStructureJSON returns the JSON encoding of DefaultKTPLSalaryStructure.
func DefaultKTPLSalaryStructureJSON() (string, error) {
	b, err := json.Marshal(DefaultKTPLSalaryStructure())
	if err != nil {
		return "", err
	}
	return string(b), nil
}
