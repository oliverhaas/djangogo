package commands

import "testing"

func TestRunserverMetadata(t *testing.T) {
	c := &runserverCommand{}
	if c.Name() != "runserver" {
		t.Errorf("Name() = %q", c.Name())
	}
	if c.Help() == "" {
		t.Error("Help() should be non-empty")
	}
}
