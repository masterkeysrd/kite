package dom_test

import (
	"testing"

	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

type idleRuntime struct{ internaldom.Runtime }

var _ internaldom.Runtime = (*idleRuntime)(nil)

// AssertInTask rejects access while the test runtime is idle.
func (*idleRuntime) AssertInTask() { panic("idle") }

func TestSelectorTaskGuards(t *testing.T) {
	if !internaldom.CheckPhases {
		t.Skip("requires kitestrict")
	}
	doc := internaldom.NewDocument()
	body := doc.Body()
	group := doc.CreateDocumentFragment()
	internaldom.BindHost(doc, &idleRuntime{})
	for name, read := range map[string]func(){
		"first":   func() { body.QuerySelector("") },
		"all":     func() { body.QuerySelectorAll("*") },
		"matches": func() { body.Matches("*") },
		"closest": func() { body.Closest("*") },
		"group":   func() { group.QuerySelector("*") },
		"doc":     func() { doc.QuerySelectorAll("*") },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if got := recover(); got != "idle" {
					t.Errorf("expected idle access guard, got %v", got)
				}
			}()
			read()
		})
	}
}

func TestSelectorScopeAndClassTokens(t *testing.T) {
	doc := internaldom.NewDocument()
	root := doc.Body()
	button := doc.CreateElement("button")
	button.SetClass("btn\tprimary")
	root.AppendChild(button)

	if root.QuerySelector("body") != nil {
		t.Error("query included the scope element")
	}
	for _, selector := range []string{".btn", ".primary", ".btn.primary"} {
		if root.QuerySelector(selector) != button {
			t.Errorf("selector %q missed the button", selector)
		}
	}
}

func TestCompoundSelectors(t *testing.T) {
	doc := internaldom.NewDocument()
	root := doc.Body()
	label := doc.CreateElement("label")
	button := doc.CreateElement("button")
	button.SetID("save")
	button.SetClass("btn primary")
	button.SetAttribute("disabled", "")
	button.SetAttribute("title", "Save, now")
	root.Append(label, doc.CreateTextNode("gap"), button)

	for _, selector := range []string{
		"button.primary#save[disabled]", "body > label + *", "body label ~ button",
		`[title="Save, now"]`, `[class~=btn]`, `[title^=Save]`, `[title$=now]`, `[title*=', ']`,
	} {
		if !button.Matches(selector) || root.QuerySelector(selector) != button {
			t.Errorf("expected %q to match", selector)
		}
	}
	if button.Closest("body") != root || button.Closest(".btn") != button {
		t.Error("closest missed an inclusive ancestor")
	}
	got := root.QuerySelectorAll("button, label, #save")
	if len(got) != 2 || got[0] != label || got[1] != button {
		t.Errorf("selector list did not return unique elements in tree order: %v", got)
	}
}
