package admin_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/urls"
)

// swArticle is a model that the setting TEST_ARTICLE_MODEL swaps out.
type swArticle struct {
	ID    int64
	Title string `orm:"max_length=100"`
}

// Meta makes the model swappable by the setting TEST_ARTICLE_MODEL.
func (swArticle) Meta() orm.Meta { return orm.Meta{Swappable: "TEST_ARTICLE_MODEL"} }

// swAlternateArticle replaces swArticle.
type swAlternateArticle struct {
	ID    int64
	Title string `orm:"max_length=100"`
}

// No Django test exists: AdminSite.register ignores a model that has been
// swapped out, so the site has no pages for it.
func TestRegisterIgnoresSwappedModel(t *testing.T) {
	db := djangotest.NewDB(t,
		djangotest.Swap("TEST_ARTICLE_MODEL", "swapped.swAlternateArticle"),
		djangotest.App("swapped", &swArticle{}, &swAlternateArticle{}),
	)
	site, err := admin.NewAdminSite(db)
	if err != nil {
		t.Fatal(err)
	}
	admin.Register[swArticle](site, admin.ModelAdmin{})
	admin.Register[swAlternateArticle](site, admin.ModelAdmin{})
	router := urls.NewRouter(site.Routes()...)
	for path, want := range map[string]int{
		"/admin/swapped/swarticle/":          http.StatusNotFound,
		"/admin/swapped/swalternatearticle/": http.StatusOK,
	} {
		rec := httptest.NewRecorder()
		staffInjector(router).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Errorf("GET %s = %d, want %d", path, rec.Code, want)
		}
	}
}
