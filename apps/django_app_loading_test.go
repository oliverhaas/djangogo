package apps_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file are ports of Django's tests/app_loading/tests.py.

// NotInstalledModel ports app_loading.not_installed.models.NotInstalledModel:
// a model type that exists in the program while no installed app declares
// it.
type NotInstalledModel struct {
	ID int64
}

// notInstalledName is the name of the model type, as get_model takes it.
var notInstalledName = reflect.TypeFor[NotInstalledModel]().Name()

// Ported from Django: tests/app_loading/tests.py::GetModelsTest.test_get_model_only_returns_installed_models
// Go: Django imports the models module of an app that is not installed; here
// the type exists and no installed app lists it among its models.
func TestGetModelOnlyReturnsInstalledModels(t *testing.T) {
	models := modelRegistry(t, newRegistry(t, plainAppsConfig{}))

	_, err := models.GetModel("not_installed." + notInstalledName)

	if !errors.Is(err, orm.ErrModelNotFound) {
		t.Errorf("GetModel: err = %v, want ErrModelNotFound", err)
	}
}

// Ported from Django: tests/app_loading/tests.py::GetModelsTest.test_get_models_only_returns_installed_models
func TestGetModelsOnlyReturnsInstalledModels(t *testing.T) {
	models := modelRegistry(t, newRegistry(t, plainAppsConfig{}))

	for _, m := range models.Models() {
		if m.Name() == notInstalledName {
			t.Errorf("Models() has %s, a model of no installed app", m.Name())
		}
	}
}

// The tests below load apps from Python eggs, zip archives on sys.path; an
// installed app here is a Go value compiled into the program.
//
// No Go counterpart: tests/app_loading/tests.py::EggLoadingTest.test_egg1: Python eggs.
// No Go counterpart: tests/app_loading/tests.py::EggLoadingTest.test_egg2: Python eggs.
// No Go counterpart: tests/app_loading/tests.py::EggLoadingTest.test_egg3: Python eggs.
// No Go counterpart: tests/app_loading/tests.py::EggLoadingTest.test_egg4: Python eggs.
// No Go counterpart: tests/app_loading/tests.py::EggLoadingTest.test_egg5: Python eggs.
