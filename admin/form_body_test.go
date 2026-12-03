package admin_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/orm"
)

// No Django test exists: Django's test client posts multipart form data, and
// the ports post url-encoded data. The admin login reads a multipart form
// too.
func TestAdminLoginMultipart(t *testing.T) {
	djangotest.EachDB(t, adminViewsModels(), func(t *testing.T, db *orm.DB) {
		env := newAdminTestEnv(t, db, registerPermModels)
		setupPermFixture(t, db, env)
		indexURL := mustReverse(t, env.router, "admin:index")
		resp := env.client.Post(mustReverse(t, env.router, "admin:login"), djangotest.Multipart{Values: url.Values{
			"next":     {indexURL},
			"username": {"super"},
			"password": {"secret"},
		}})
		djangotest.AssertRedirects(t, resp, indexURL)
	})
}

// No Django test exists: the add, change and delete views read to_field from
// the form, as Django's _changeform_view and _delete_view read request.POST,
// so a form over DATA_UPLOAD_MAX_NUMBER_FIELDS gets 400 and changes nothing.
func TestAdminFormOverUploadLimits(t *testing.T) {
	djangotest.EachDB(t, adminViewsModels(), func(t *testing.T, db *orm.DB) {
		env := popupEnv(t, db)
		instance := create(t, db, &Actor{Name: "David Tennant", Age: 45})
		changeURL := mustReverse(t, env.router, "admin:admin_views_actor_change", instance.ID)
		cfg := files.CurrentConfig()
		cfg.DataUploadMaxNumberFields = 1
		t.Cleanup(files.Configure(cfg))
		for _, path := range []string{
			mustReverse(t, env.router, "admin:admin_views_actor_add"),
			changeURL,
			mustReverse(t, env.router, "admin:admin_views_actor_delete", instance.ID),
		} {
			resp := env.client.Post(path, url.Values{"name": {"Troy McClure"}, "age": {"55"}, "post": {"yes"}})
			djangotest.AssertStatus(t, resp, http.StatusBadRequest)
		}
		djangotest.AssertContains(t, env.client.Get(changeURL), "David Tennant")
	})
}
