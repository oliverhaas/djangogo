package admin_test

import (
	"fmt"
	"io"
	"net/url"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/orm"
)

// avTempStorage is the temp_storage of Django's admin_views models.
// pictureEnv points it at a new temporary directory.
var avTempStorage = &files.FileSystemStorage{}

// Gallery stands in for tests/admin_views/models.py::Gallery.
type Gallery struct {
	ID   int64
	Name string `orm:"max_length=100"`
}

// Picture stands in for tests/admin_views/models.py::Picture.
type Picture struct {
	ID      int64
	Name    string          `orm:"max_length=100"`
	Image   orm.FieldFile   `orm:"upload_to=test_upload"`
	Gallery orm.FK[Gallery] `orm:"on_delete=cascade;related_name=pictures"`
}

// Meta stores the images in avTempStorage.
func (Picture) Meta() orm.Meta {
	return orm.Meta{Storage: map[string]files.Storage{"Image": avTempStorage}}
}

// pictureModels are the admin_views models with Gallery and Picture.
func pictureModels() []any {
	return append(adminViewsModels(), djangotest.App("admin_views", &Gallery{}, &Picture{}))
}

// pictureEnv returns a test environment with Django's GalleryAdmin and
// PictureAdmin, picture under the latter, logged in as a superuser, and
// avTempStorage in a new temporary directory.
func pictureEnv(t *testing.T, db *orm.DB, picture admin.ModelAdmin) *adminTestEnv {
	t.Helper()
	avTempStorage.Location = t.TempDir()
	env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
		admin.Register[Gallery](site, admin.ModelAdmin{
			Inlines: []admin.Inline{admin.TabularInline[Gallery, Picture](admin.InlineModelAdmin{Extra: new(1)})},
		})
		admin.Register[Picture](site, picture)
	})
	env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
	return env
}

// newPicture creates a picture of gallery whose image names a file.
func newPicture(t *testing.T, db *orm.DB, name string, gallery *Gallery) *Picture {
	t.Helper()
	p := &Picture{Name: name, Image: orm.FieldFile{Name: "test_upload/" + name + ".file1"}}
	p.Gallery.SetKey(gallery.ID)
	return create(t, db, p)
}

// Ported from Django: tests/admin_views/tests.py::AdminInlineFileUploadTest.test_form_has_multipart_enctype
// Ported from Django: tests/admin_views/tests.py::AdminInlineFileUploadTest.test_inline_file_upload_edit_validation_error_post
func TestAdminInlineFileUpload(t *testing.T) {
	djangotest.EachDB(t, pictureModels(), func(t *testing.T, db *orm.DB) {
		env := pictureEnv(t, db, admin.ModelAdmin{})
		gallery := create(t, db, &Gallery{Name: "Test Gallery"})
		picture := newPicture(t, db, "Test Picture", gallery)
		changeURL := mustReverse(t, env.router, "admin:admin_views_gallery_change", gallery.ID)

		t.Run("test_form_has_multipart_enctype", func(t *testing.T) {
			resp := env.client.Get(changeURL)
			if v := ctxVal(t, resp, "has_file_field"); v != true {
				t.Errorf("has_file_field = %v, want true", v)
			}
			djangotest.AssertContains(t, resp, `enctype="multipart/form-data"`)
		})
		// Inline file uploads correctly display prior data (#10002).
		t.Run("test_inline_file_upload_edit_validation_error_post", func(t *testing.T) {
			resp := env.client.Post(changeURL, url.Values{
				"name":                   {"Test Gallery"},
				"pictures-TOTAL_FORMS":   {"2"},
				"pictures-INITIAL_FORMS": {"1"},
				"pictures-MAX_NUM_FORMS": {"0"},
				"pictures-0-id":          {fmt.Sprint(picture.ID)},
				"pictures-0-gallery":     {fmt.Sprint(gallery.ID)},
				"pictures-0-name":        {"Test Picture"},
				"pictures-0-image":       {""},
				"pictures-1-id":          {""},
				"pictures-1-gallery":     {fmt.Sprint(gallery.ID)},
				"pictures-1-name":        {"Test Picture 2"},
				"pictures-1-image":       {""},
			})
			djangotest.AssertContains(t, resp, "Currently")
		})
	})
}

// No Django test exists: Django's admin tests upload files only in Selenium.
// The add form, the form of an inline and the forms of list_editable save
// the uploaded files.
func TestAdminFileUploadSaves(t *testing.T) {
	djangotest.EachDB(t, pictureModels(), func(t *testing.T, db *orm.DB) {
		env := pictureEnv(t, db, admin.ModelAdmin{ListDisplay: []string{"name", "image"}, ListEditable: []string{"image"}})
		gallery := create(t, db, &Gallery{Name: "Test Gallery"})
		// stored returns the content of the image of the picture named
		// name.
		stored := func(t *testing.T, name string) string {
			t.Helper()
			p, err := orm.Query[Picture](db).Filter("name", name).Get(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			f, err := avTempStorage.Open(p.Image.Name)
			if err != nil {
				t.Fatalf("open %q: %v", p.Image.Name, err)
			}
			defer f.Close()
			b, err := io.ReadAll(f)
			if err != nil {
				t.Fatal(err)
			}
			return string(b)
		}
		upload := func(name, content string) []*files.UploadedFile {
			return []*files.UploadedFile{files.NewSimpleUploadedFile(name, []byte(content), "text/plain")}
		}

		t.Run("add form", func(t *testing.T) {
			resp := env.client.Post(mustReverse(t, env.router, "admin:admin_views_picture_add"), djangotest.Multipart{
				Values: map[string][]string{"name": {"Added"}, "gallery": {fmt.Sprint(gallery.ID)}},
				Files:  files.UploadedFiles{"image": upload("added.txt", "added content")},
			})
			djangotest.AssertStatus(t, resp, 302)
			if got := stored(t, "Added"); got != "added content" {
				t.Errorf("stored image = %q, want %q", got, "added content")
			}
		})
		t.Run("inline", func(t *testing.T) {
			resp := env.client.Post(mustReverse(t, env.router, "admin:admin_views_gallery_change", gallery.ID),
				djangotest.Multipart{
					Values: map[string][]string{
						"name":                   {"Test Gallery"},
						"pictures-TOTAL_FORMS":   {"1"},
						"pictures-INITIAL_FORMS": {"0"},
						"pictures-MAX_NUM_FORMS": {"0"},
						"pictures-0-gallery":     {fmt.Sprint(gallery.ID)},
						"pictures-0-name":        {"Inline"},
					},
					Files: files.UploadedFiles{"pictures-0-image": upload("inline.txt", "inline content")},
				})
			djangotest.AssertStatus(t, resp, 302)
			if got := stored(t, "Inline"); got != "inline content" {
				t.Errorf("stored image = %q, want %q", got, "inline content")
			}
		})
		t.Run("list_editable", func(t *testing.T) {
			p := newPicture(t, db, "Listed", gallery)
			changelist := mustReverse(t, env.router, "admin:admin_views_picture_changelist")
			djangotest.AssertContains(t, env.client.Get(changelist), `enctype="multipart/form-data"`)
			resp := env.client.Post(changelist, djangotest.Multipart{
				Values: map[string][]string{
					"form-TOTAL_FORMS":   {"1"},
					"form-INITIAL_FORMS": {"1"},
					"form-MAX_NUM_FORMS": {"0"},
					"form-0-id":          {fmt.Sprint(p.ID)},
					"_save":              {"Save"},
				},
				Files: files.UploadedFiles{"form-0-image": upload("listed.txt", "listed content")},
			})
			djangotest.AssertStatus(t, resp, 302)
			if got := stored(t, "Listed"); got != "listed content" {
				t.Errorf("stored image = %q, want %q", got, "listed content")
			}
		})
	})
}
