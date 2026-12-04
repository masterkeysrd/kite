package stage

import (
	"testing"

	"github.com/masterkeysrd/kite/kitex"
)

func TestStage_Register(t *testing.T) {
	stg := New()
	stg.Register("Button", []Scene{
		{
			Name: "Default",
			Render: func(c *Context) kitex.Node {
				return nil
			},
		},
	})

	if len(stg.components) != 1 {
		t.Fatalf("expected 1 component, got %d", len(stg.components))
	}
	scenes, ok := stg.components["Button"]
	if !ok {
		t.Fatal("expected component 'Button' to exist")
	}
	if len(scenes) != 1 {
		t.Fatalf("expected 1 scene, got %d", len(scenes))
	}
	if scenes[0].Name != "Default" {
		t.Errorf("expected scene name 'Default', got %q", scenes[0].Name)
	}
}

func TestContext_ControlsRegistration(t *testing.T) {
	values := make(map[string]any)
	setVal := func(name string, val any) {
		values[name] = val
	}

	c := NewContext(values, setVal, nil)

	// First query registers controls and sets defaults
	txtVal := c.Text("TextControl", "default-text")
	boolVal := c.Bool("BoolControl", true)
	selectVal := c.Select("SelectControl", []string{"a", "b"}, "a")

	if txtVal != "default-text" {
		t.Errorf("expected text default-text, got %q", txtVal)
	}
	if boolVal != true {
		t.Errorf("expected bool true, got %v", boolVal)
	}
	if selectVal != "a" {
		t.Errorf("expected select a, got %q", selectVal)
	}

	// Verify they are registered in metadata
	ctrls := c.Controls()
	if len(ctrls) != 3 {
		t.Fatalf("expected 3 controls, got %d", len(ctrls))
	}

	types := make(map[string]ControlType)
	for _, ctrl := range ctrls {
		types[ctrl.Name] = ctrl.Type
	}

	if types["TextControl"] != ControlTypeText {
		t.Errorf("expected TextControl type text, got %q", types["TextControl"])
	}
	if types["BoolControl"] != ControlTypeBool {
		t.Errorf("expected BoolControl type bool, got %q", types["BoolControl"])
	}
	if types["SelectControl"] != ControlTypeSelect {
		t.Errorf("expected SelectControl type select, got %q", types["SelectControl"])
	}

	// Subsequent query retrieves updated value from map
	values["TextControl"] = "new-text"
	newTxtVal := c.Text("TextControl", "default-text")
	if newTxtVal != "new-text" {
		t.Errorf("expected retrieved value new-text, got %q", newTxtVal)
	}
}

func TestContext_ActionLogs(t *testing.T) {
	logAddedCount := 0
	c := NewContext(nil, nil, func() {
		logAddedCount++
	})

	c.Log("action 1")
	c.Log("action 2")

	logs := c.Logs()
	if len(logs) != 2 {
		t.Fatalf("expected 2 logs, got %d", len(logs))
	}
	if logs[0].Message != "action 1" {
		t.Errorf("expected first log message 'action 1', got %q", logs[0].Message)
	}
	if logs[1].Message != "action 2" {
		t.Errorf("expected second log message 'action 2', got %q", logs[1].Message)
	}
	if logAddedCount != 2 {
		t.Errorf("expected callback called 2 times, got %d", logAddedCount)
	}

	c.ClearLogs()
	if len(c.Logs()) != 0 {
		t.Errorf("expected logs cleared, got %d items", len(c.Logs()))
	}
	if logAddedCount != 3 { // clear triggers callback too
		t.Errorf("expected callback called 3 times after clear, got %d", logAddedCount)
	}
}
