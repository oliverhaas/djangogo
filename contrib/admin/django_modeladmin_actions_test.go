package admin_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Ported from Django: tests/modeladmin/test_actions.py::AdminActionsTests.test_get_actions_respects_permissions
//
// Go: CustomPermissions["custom"] is the has_custom_permission method of
// Django's BandAdmin. The permissions of an action are part of the value
// that Register stores, so each case registers the admin on a fresh site
// instead of changing allowed_permissions in place.
func TestGetActionsRespectsPermissions(t *testing.T) {
	djangotest.EachDB(t, modeladminCheckModels(), func(t *testing.T, db *orm.DB) {
		ctx := t.Context()
		if _, err := auth.SyncPermissions(ctx, db); err != nil {
			t.Fatalf("SyncPermissions: %v", err)
		}
		ct, err := contenttypes.GetByNaturalKey(ctx, db, "modeladmin", "band")
		if err != nil {
			t.Fatalf("GetByNaturalKey: %v", err)
		}
		if err := orm.Query[auth.Permission](db).Create(ctx, &auth.Permission{
			Name: "custom", Codename: "custom_band", ContentTypeID: ct.ID,
		}); err != nil {
			t.Fatalf("create permission: %v", err)
		}
		superuser := createTestUser(t, db, "super", "secret", true, true)
		users := map[string]*auth.User{}
		for _, userType := range []string{"view", "add", "change", "delete", "custom"} {
			user := createTestUser(t, db, userType+"user", "secret", true, false)
			p, err := orm.Query[auth.Permission](db).Get(ctx, "content_type_id", ct.ID, "codename", userType+"_band")
			if err != nil {
				t.Fatalf("get permission %s_band: %v", userType, err)
			}
			if err := user.AddPermissions(ctx, db, &p); err != nil {
				t.Fatalf("AddPermissions: %v", err)
			}
			users[userType] = user
		}
		hasCustomPermission := func(r *http.Request) bool {
			user, err := auth.RequestUser(r)
			if err != nil {
				return false
			}
			ok, err := auth.HasPerm(r.Context(), db, user, "modeladmin.custom_band")
			return err == nil && ok
		}

		for _, tc := range []struct {
			permission string
			user       *auth.User
			want       []string
		}{
			{"", users["view"], []string{"custom_action"}},
			{"view", superuser, []string{"delete_selected", "custom_action"}},
			{"view", users["view"], []string{"custom_action"}},
			{"add", users["add"], []string{"custom_action"}},
			{"change", users["change"], []string{"custom_action"}},
			{"delete", users["delete"], []string{"delete_selected", "custom_action"}},
			{"custom", users["custom"], []string{"custom_action"}},
		} {
			t.Run(tc.permission+"_"+tc.user.Username, func(t *testing.T) {
				action := admin.Action{Name: "custom_action"}
				if tc.permission != "" {
					action.Permissions = []string{tc.permission}
				}
				site := checkSite(t, db, func(site *admin.AdminSite) {
					admin.Register[Band](site, admin.ModelAdmin{
						Actions:           []admin.Action{action},
						CustomPermissions: map[string]func(r *http.Request) bool{"custom": hasCustomPermission},
					})
				})
				r := httptest.NewRequest(http.MethodGet, "/", nil)
				r = r.WithContext(auth.WithUser(r.Context(), tc.user))
				djangotest.AssertEqual(t, admin.ActionNames(site, "modeladmin", "band", r), tc.want)
			})
		}
	})
}

// Ported from Django: tests/modeladmin/test_actions.py::AdminActionsTests.test_actions_inheritance
//
// Go: a ModelAdmin is a struct value without subclasses. A copy of the value
// stands in for AdminA, and a copy with nil Actions stands in for AdminB,
// whose actions = None drops the actions of its superclass.
func TestActionsInheritance(t *testing.T) {
	djangotest.EachDB(t, modeladminCheckModels(), func(t *testing.T, db *orm.DB) {
		adminBase := admin.ModelAdmin{Actions: []admin.Action{{Name: "custom_action"}}}
		adminA := adminBase
		adminB := adminBase
		adminB.Actions = nil

		site := checkSite(t, db, func(site *admin.AdminSite) { admin.Register[Band](site, adminA) })
		names, _ := admin.BaseActions(site, "modeladmin", "band")
		djangotest.AssertEqual(t, names, []string{"delete_selected", "custom_action"})

		site = checkSite(t, db, func(site *admin.AdminSite) { admin.Register[Band](site, adminB) })
		names, _ = admin.BaseActions(site, "modeladmin", "band")
		djangotest.AssertEqual(t, names, []string{"delete_selected"})
	})
}

// Ported from Django: tests/modeladmin/test_actions.py::AdminActionsTests.test_global_actions_description
func TestGlobalActionsDescription(t *testing.T) {
	djangotest.EachDB(t, modeladminCheckModels(), func(t *testing.T, db *orm.DB) {
		site := checkSite(t, db, func(site *admin.AdminSite) {
			site.AddAction(admin.Action{Name: "global_action_1", Description: "Site-wide admin action 1."})
			site.AddAction(admin.Action{Name: "global_action_2"})
			admin.Register[Band](site, admin.ModelAdmin{})
		})
		_, descriptions := admin.BaseActions(site, "modeladmin", "band")
		djangotest.AssertEqual(t, descriptions, []string{
			"Delete selected %(verbose_name_plural)s",
			"Site-wide admin action 1.",
			"Global action 2",
		})
	})
}

// Ported from Django: tests/modeladmin/test_actions.py::AdminActionsTests.test_actions_replace_global_action
//
// Go: a fresh site stands in for the default admin.site.
func TestActionsReplaceGlobalAction(t *testing.T) {
	djangotest.EachDB(t, modeladminCheckModels(), func(t *testing.T, db *orm.DB) {
		site := checkSite(t, db, func(site *admin.AdminSite) {
			site.AddAction(admin.Action{Name: "custom_action_1", Description: "Site-wide admin action 1."})
			site.AddAction(admin.Action{Name: "custom_action_2", Description: "Site-wide admin action 2."})
			admin.Register[Band](site, admin.ModelAdmin{Actions: []admin.Action{
				{Name: "custom_action_1", Description: "Local admin action 1."},
				{Name: "custom_action_2", Description: "Local admin action 2."},
			}})
		})
		assertIsValid(t, site)
		names, descriptions := admin.BaseActions(site, "modeladmin", "band")
		var got []string
		for i, name := range names {
			if strings.HasPrefix(name, "custom_action") {
				got = append(got, descriptions[i])
			}
		}
		djangotest.AssertEqual(t, got, []string{"Local admin action 1.", "Local admin action 2."})
	})
}
