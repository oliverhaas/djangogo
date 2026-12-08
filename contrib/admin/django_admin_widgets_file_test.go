package admin_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// Ported from Django: tests/admin_widgets/tests.py::AdminFileWidgetTests.test_render
// Ported from Django: tests/admin_widgets/tests.py::AdminFileWidgetTests.test_render_with_attrs_id
// Ported from Django: tests/admin_widgets/tests.py::AdminFileWidgetTests.test_render_required
// Ported from Django: tests/admin_widgets/tests.py::AdminFileWidgetTests.test_render_disabled
// Ported from Django: tests/admin_widgets/tests.py::AdminFileWidgetTests.test_render_checked
// Ported from Django: tests/admin_widgets/tests.py::AdminFileWidgetTests.test_readonly_fields
func TestAdminFileWidget(t *testing.T) {
	djangotest.EachDB(t, widgetRelatedModels(), func(t *testing.T, db *orm.DB) {
		band := create(t, db, &WidgetBand{Name: "Linkin Park"})
		album := &WidgetAlbum{Name: "Hybrid Theory", CoverArt: orm.FieldFile{Name: `albums\hybrid_theory.jpg`}}
		album.Band.SetKey(band.UUID)
		create(t, db, album)
		m, _ := modelField(t, db, "admin_widgets.WidgetAlbum", "CoverArt")
		coverArt, err := m.File(album, "cover_art")
		if err != nil {
			t.Fatal(err)
		}
		storage, err := files.Default()
		if err != nil {
			t.Fatal(err)
		}
		storageURL, err := storage.URL("")
		if err != nil {
			t.Fatal(err)
		}
		currently := `<p class="file-upload">Currently: <a href="` + storageURL +
			`albums/hybrid_theory.jpg">albums\hybrid_theory.jpg</a>`

		t.Run("test_render", func(t *testing.T) {
			w := admin.NewAdminFileWidget(nil)
			djangotest.AssertHTMLEqual(t, w.Render("test", *coverArt, nil), currently+` `+
				`<span class="clearable-file-input">`+
				`<input type="checkbox" name="test-clear" id="test-clear_id"> `+
				`<label for="test-clear_id">Clear</label></span><br>`+
				`Change: <input type="file" name="test"></p>`)
			djangotest.AssertHTMLEqual(t,
				w.Render("test", files.NewSimpleUploadedFile("test", []byte("content"), ""), nil),
				`<input type="file" name="test">`)
		})
		t.Run("test_render_with_attrs_id", func(t *testing.T) {
			w := admin.NewAdminFileWidget(nil)
			djangotest.AssertHTMLEqual(t, w.Render("test", *coverArt, forms.Attrs{"id": "test_id"}), currently+` `+
				`<span class="clearable-file-input">`+
				`<input type="checkbox" name="test-clear" id="test-clear_id"> `+
				`<label for="test-clear_id">Clear</label></span><br>`+
				`Change: <input type="file" name="test" id="test_id"></p>`)
		})
		t.Run("test_render_required", func(t *testing.T) {
			w := admin.NewAdminFileWidget(nil)
			w.IsRequired = true
			djangotest.AssertHTMLEqual(t, w.Render("test", *coverArt, nil), currently+
				`<br>Change: <input type="file" name="test"></p>`)
		})
		t.Run("test_render_disabled", func(t *testing.T) {
			w := admin.NewAdminFileWidget(forms.Attrs{"disabled": true})
			djangotest.AssertHTMLEqual(t, w.Render("test", *coverArt, nil), currently+` `+
				`<span class="clearable-file-input">`+
				`<input type="checkbox" name="test-clear" id="test-clear_id" disabled>`+
				`<label for="test-clear_id">Clear</label></span><br>`+
				`Change: <input type="file" name="test" disabled></p>`)
		})
		t.Run("test_render_checked", func(t *testing.T) {
			w := admin.NewAdminFileWidget(nil)
			w.Checked = true
			djangotest.AssertHTMLEqual(t, w.Render("test", *coverArt, nil), currently+` `+
				`<span class="clearable-file-input">`+
				`<input type="checkbox" name="test-clear" id="test-clear_id" checked>`+
				`<label for="test-clear_id">Clear</label></span><br>`+
				`Change: <input type="file" name="test" checked></p>`)
		})
		// File widgets should render as a link when they're marked "read
		// only."
		t.Run("test_readonly_fields", func(t *testing.T) {
			env := widgetEnv(t, db, admin.ModelAdmin{
				Fields:         []any{"name", "cover_art"},
				ReadonlyFields: []string{"cover_art"},
			})
			env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
			resp := env.client.Get(mustReverse(t, env.router, "admin:admin_widgets_widgetalbum_change", album.ID))
			djangotest.AssertContains(t, resp,
				`<div class="readonly"><a href="`+storageURL+`albums/hybrid_theory.jpg">`+
					`albums\hybrid_theory.jpg</a></div>`, djangotest.HTML())
			djangotest.AssertNotContains(t, resp,
				`<input type="file" name="cover_art" id="id_cover_art">`, djangotest.HTML())
			resp = env.client.Get(mustReverse(t, env.router, "admin:admin_widgets_widgetalbum_add"))
			djangotest.AssertContains(t, resp, `<div class="readonly">-</div>`, djangotest.HTML())
		})
	})
}
