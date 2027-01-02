package lib

import (
	"context"
	"net/http"
	"os"
	"regexp"
	"testing"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestGetPlugin(t *testing.T) {
	p := GetPlugin()
	if p.Name != "lariv.hr_salary" {
		t.Fatalf("Name = %q, want lariv.hr_salary", p.Name)
	}
	if len(p.Register) != 1 || p.Register[0].Name != RegisterPhaseMeta.Name {
		t.Fatalf("unexpected Register phases: %+v", p.Register)
	}
}

func TestRoutesRegisterWithoutServeMuxConflict(t *testing.T) {
	mux := http.NewServeMux()
	noop := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	for _, spec := range routes {
		mux.Handle(spec.method+" "+spec.path, noop)
		if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
			mux.Handle(spec.method+" "+httplib.PartialPath(spec.path), noop)
		}
		if spec.method == http.MethodGet {
			mux.Handle(http.MethodGet+" "+httplib.NavPath(spec.path), noop)
		}
	}
}

func TestInstallRegistersHooksLinksAddonAndTile(t *testing.T) {
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	_ = userslib.InstallRoleCatalog(app)
	hr.SeedExtensions(app)

	if err := Install(app); err != nil {
		t.Fatal(err)
	}

	// Employee detail link.
	foundLink := false
	for _, link := range hr.EmployeeDetailLinks(app) {
		if link.Key == "salary" {
			foundLink = true
			u, err := link.URL(app, context.Background(), 42)
			if err != nil {
				t.Fatalf("URL error: %v", err)
			}
			if u != "/dashboard/hr/employees/42/salary" {
				t.Fatalf("salary link URL = %q", u)
			}
		}
	}
	if !foundLink {
		t.Fatal("missing salary employee detail link")
	}

	// Preferences addon.
	foundAddon := false
	for _, addon := range hr.PreferencesAddons(app) {
		if addon.ID == "hr_salary" {
			foundAddon = true
		}
	}
	if !foundAddon {
		t.Fatal("missing hr_salary preferences addon")
	}

	// Employee creation hook.
	foundHook := false
	for _, hook := range hr.EmployeeCreatedHooks(app) {
		if hook.Key == Namespace && hook.Run != nil {
			foundHook = true
		}
	}
	if !foundHook {
		t.Fatal("missing hr_salary employee created hook")
	}

	// Salary must not appear in the shared HR sidebar (it lives in the employee sidebar).
	for _, item := range hr.SidebarItems(app) {
		if item.Key == "salary" {
			t.Fatal("salary sidebar item should not be registered in shared HR sidebar")
		}
	}

	// Web component registered.
	wcReg, ok := app.GetItem[*map[string]webcomponents.Component]("web_components")
	if !ok || wcReg == nil {
		t.Fatal("web_components registry missing")
	}
	if _, ok := (*wcReg)["lariv-input-salary-structure"]; !ok {
		t.Fatal("missing lariv-input-salary-structure web component")
	}

	// Dashboard tile icon validity.
	tile, ok := app.GetItem[dashboard.AppTile]("dashboard", "apps", "p_hr_salary")
	if !ok {
		t.Fatal("missing p_hr_salary dashboard tile")
	}
	if _, _, ok := webcomponents.IconSVG(tile.Icon); !ok {
		t.Fatalf("dashboard tile icon %q is not valid", tile.Icon)
	}

	// Bus services registered.
	if _, ok := app.GetItem[GetEmployeeSalaryFunc](Namespace, "services", "get_employee_salary"); !ok {
		t.Fatal("missing get_employee_salary service")
	}
	if _, ok := app.GetItem[SearchEmployeeSalariesFunc](Namespace, "services", "search_employee_salaries"); !ok {
		t.Fatal("missing search_employee_salaries service")
	}
	if _, ok := app.GetItem[SaveEmployeeSalaryFunc](Namespace, "services", "save_employee_salary"); !ok {
		t.Fatal("missing save_employee_salary service")
	}
	if _, ok := app.GetItem[DeleteEmployeeSalaryFunc](Namespace, "services", "delete_employee_salary"); !ok {
		t.Fatal("missing delete_employee_salary service")
	}
	if _, ok := app.GetItem[EvaluateSalaryFunc](Namespace, "services", "evaluate_salary"); !ok {
		t.Fatal("missing evaluate_salary service")
	}
	if _, ok := app.GetItem[GetSalaryPreferencesFunc](Namespace, "services", "get_salary_preferences"); !ok {
		t.Fatal("missing get_salary_preferences service")
	}
	if _, ok := app.GetItem[SaveSalaryPreferencesFunc](Namespace, "services", "save_salary_preferences"); !ok {
		t.Fatal("missing save_salary_preferences service")
	}
}

func TestNoHardcodedColorsInHrSalary(t *testing.T) {
	forbidden := []*regexp.Regexp{
		regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b`),
		regexp.MustCompile(`\b(?:rgba?|hsla?|oklch|oklab)\(`),
		regexp.MustCompile(`:host-context\(`),
	}
	for _, path := range []string{
		"js/lariv-input-salary-structure.js",
		"fragments/pages.templ",
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		text := string(data)
		for _, re := range forbidden {
			if match := re.FindString(text); match != "" {
				t.Errorf("%s contains forbidden color/theme token %q", path, match)
			}
		}
	}
}
