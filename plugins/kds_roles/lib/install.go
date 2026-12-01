package lib

import (
	"github.com/lariv-in/lariv/core"
	bankaccounts "github.com/lariv-in/lariv/plugins/bank_accounts/lib"
	companies "github.com/lariv-in/lariv/plugins/companies/lib"
	contacts "github.com/lariv-in/lariv/plugins/contacts/lib"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecreditnotes "github.com/lariv-in/lariv/plugins/finance_creditnotes/lib"
	financeinvoices "github.com/lariv-in/lariv/plugins/finance_invoices/lib"
	financepayments "github.com/lariv-in/lariv/plugins/finance_payments/lib"
	financeproducts "github.com/lariv-in/lariv/plugins/finance_products/lib"
	financepurchases "github.com/lariv-in/lariv/plugins/finance_purchases/lib"
	financetaxes "github.com/lariv-in/lariv/plugins/finance_taxes/lib"
	financeparties "github.com/lariv-in/lariv/plugins/finance_transacting_parties/lib"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	hrattendance "github.com/lariv-in/lariv/plugins/hr_attendance/lib"
	hrholidays "github.com/lariv-in/lariv/plugins/hr_holidays/lib"
	hrleaves "github.com/lariv-in/lariv/plugins/hr_leaves/lib"
	hrovertime "github.com/lariv-in/lariv/plugins/hr_overtime/lib"
	inventory "github.com/lariv-in/lariv/plugins/inventory/lib"
	tasks "github.com/lariv-in/lariv/plugins/tasks/lib"
	transactingparty "github.com/lariv-in/lariv/plugins/transacting_party/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const (
	RoleAccountant      = "accountant"
	RoleLaserProgrammer = "laser_programmer"
	RoleVMCProgrammer   = "vmc_programmer"
)

const (
	tileAccounting   = "lariv.finance_accounts"
	tileTasks        = "p_tasks"
	tileHR           = "p_hr"
	tileInventory    = "p_inventory"
	tileContacts     = "lariv.contacts"
	tileCompanies    = "lariv.companies"
	tileBankAccounts = "lariv.bank_accounts"
)

// Install registers the KDS Tagore roles and appends them to the allowlists and launchpad tiles
// those plugins already installed.
func Install(app *core.App) error {
	roles := []usersLib.Role{
		{Name: RoleAccountant, Title: "Accountant", Description: "Accounting, Tasks, HR, Inventory, Contacts, Companies, and Bank Accounts."},
		{Name: RoleLaserProgrammer, Title: "Laser Programmer", Description: "Holidays, Attendance, Leaves, Overtime, and Tasks."},
		{Name: RoleVMCProgrammer, Title: "VMC Programmer", Description: "Holidays, Attendance, Leaves, Overtime, and Tasks."},
	}
	for _, role := range roles {
		if err := usersLib.RegisterRole(app, role); err != nil {
			return err
		}
	}
	if err := grant(app, RoleAccountant, accountantAllowlists(), accountantTiles()); err != nil {
		return err
	}
	if err := grant(app, RoleLaserProgrammer, programmerAllowlists(), programmerTiles()); err != nil {
		return err
	}
	return grant(app, RoleVMCProgrammer, programmerAllowlists(), programmerTiles())
}

func grant(app *core.App, role string, allowlists, tiles []string) error {
	for _, name := range allowlists {
		if err := usersLib.GrantAllowlist(app, name, role); err != nil {
			return err
		}
	}
	for _, key := range tiles {
		if err := dashboard.GrantTileRole(app, key, role); err != nil {
			return err
		}
	}
	return nil
}

func accountantTiles() []string {
	return []string{tileAccounting, tileTasks, tileHR, tileInventory, tileContacts, tileCompanies, tileBankAccounts}
}

func programmerTiles() []string {
	return []string{tileHR, tileTasks}
}

func accountantAllowlists() []string {
	return append([]string{
		financeaccounts.AllowAccess,
		financeinvoices.AllowAccess,
		financepayments.AllowAccess,
		financeproducts.AllowAccess,
		financetaxes.AllowAccess,
		financepurchases.AllowAccess,
		financecreditnotes.AllowAccess,
		financeparties.AllowAccess,
		companies.AllowAccess,
		bankaccounts.AllowAccess,
		contacts.AllowAccess,
		transactingparty.AllowAccess,
		inventory.AllowView,
		inventory.AllowMutate,
	}, programmerAllowlists()...)
}

func programmerAllowlists() []string {
	return []string{
		hr.AllowHrHome,
		hrholidays.AllowView,
		hrattendance.AllowView,
		hrleaves.AllowView,
		hrovertime.AllowView,
		tasks.AllowView,
		tasks.AllowMutate,
		usersLib.AllowSelect,
	}
}
