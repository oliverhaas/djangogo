package fixtures_test

// Ports of the LoadData test cases of tests/auth_tests/test_models.py, with
// the fixtures of tests/auth_tests/fixtures.

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// authRegularFixture is tests/auth_tests/fixtures/regular.json.
const authRegularFixture = `[
    {
        "pk": 1,
        "model": "auth.group",
        "fields": {
            "name": "my_group",
            "permissions": []
        }
    },
    {
        "pk": 1,
        "model": "auth.user",
        "fields": {
            "username": "my_username",
            "first_name": "",
            "last_name": "",
            "is_active": true,
            "is_superuser": true,
            "is_staff": true,
            "last_login": "2012-01-13 00:14:00",
            "groups": [
                1
            ],
            "user_permissions": [],
            "password": "pbkdf2_sha256$10000$LUyhxJjuLwXF$f6Zbpnx1L5dPze8m0itBaHMDyZ/n6JyhuavQy2RrBIM=",
            "email": "email@example.com",
            "date_joined": "2012-01-13 00:14:00"
        }
    }
]`

// authNaturalFixture is tests/auth_tests/fixtures/natural.json.
const authNaturalFixture = `[
    {
        "pk": 1,
        "model": "auth.group",
        "fields": {
            "name": "my_group",
            "permissions": []
        }
    },
    {
        "pk": 1,
        "model": "auth.user",
        "fields": {
            "username": "my_username",
            "first_name": "",
            "last_name": "",
            "is_active": true,
            "is_superuser": true,
            "is_staff": true,
            "last_login": "2012-01-13 00:14:00",
            "groups": [
                [
                    "my_group"
                ]
            ],
            "user_permissions": [],
            "password": "pbkdf2_sha256$10000$LUyhxJjuLwXF$f6Zbpnx1L5dPze8m0itBaHMDyZ/n6JyhuavQy2RrBIM=",
            "email": "email@example.com",
            "date_joined": "2012-01-13 00:14:00"
        }
    }
]`

// assertUserAddedToGroup loads fixture, saved as name, and checks that the
// only group of the user my_username is my_group
// (test_user_is_created_and_added_to_group).
func assertUserAddedToGroup(t *testing.T, name, fixture string) {
	t.Helper()
	eachFixtureApp(t, func(t *testing.T, h *fixtureHarness) {
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, []byte(fixture), 0o600); err != nil {
			t.Fatal(err)
		}
		h.loaddata(path, "-v", "0")
		ctx := context.Background()
		user, err := orm.Query[auth.User](h.db).Get(ctx, "username", "my_username")
		if err != nil {
			t.Fatal(err)
		}
		group, err := orm.Query[auth.Group](h.db).Get(ctx, "name", "my_group")
		if err != nil {
			t.Fatal(err)
		}
		got, err := orm.Many[auth.Group](h.db, &user, "groups").Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.ID, group.ID)
	})
}

// Ported from Django: tests/auth_tests/test_models.py::LoadDataWithoutNaturalKeysTestCase.test_user_is_created_and_added_to_group
func TestLoadDataWithoutNaturalKeysUserAddedToGroup(t *testing.T) {
	assertUserAddedToGroup(t, "regular.json", authRegularFixture)
}

// Ported from Django: tests/auth_tests/test_models.py::LoadDataWithNaturalKeysTestCase.test_user_is_created_and_added_to_group
func TestLoadDataWithNaturalKeysUserAddedToGroup(t *testing.T) {
	assertUserAddedToGroup(t, "natural.json", authNaturalFixture)
}
