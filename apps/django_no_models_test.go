package apps_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/apps"
)

// noModelsApp ports the no_models app, which has no models.py file.
type noModelsApp struct{}

// Name returns the dotted name of the app.
func (noModelsApp) Name() string { return "no_models" }

// Ported from Django: tests/no_models/tests.py::NoModelTests.test_no_models
//
// It is possible to load an app with no models.py file. Go: such an app does
// not implement apps.ModelProvider, Django's models_module of None.
func TestNoModels(t *testing.T) {
	reg := newRegistry(t, noModelsApp{})
	appConfig, err := reg.ByLabel("no_models")
	if err != nil {
		t.Fatalf("ByLabel(no_models): %v", err)
	}
	if _, ok := appConfig.(apps.ModelProvider); ok {
		t.Error("the no_models app is a ModelProvider")
	}
}
