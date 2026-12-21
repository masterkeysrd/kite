package integration_test

import (
	"context"
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
)

type reports struct {
	testing.TB
	fatals, failures int
}

func (r *reports) Fatalf(string, ...any) { r.fatals++ }
func (r *reports) Errorf(string, ...any) { r.failures++ }

func TestAccessibleAssertions(t *testing.T) {
	doc := gfx.NewDocument()
	b := element.Button("Save draft")
	doc.Body().AppendChild(b)
	domtest.Expect(t, b).ToBeInTheDocument().ToHaveAccessibleName("Save draft").
		ToHaveTextContent("draft").ToHaveExactTextContent("Save draft")
	domtest.ExpectNone(t, nil)
	r := &reports{TB: t}
	domtest.Expect(r, b).ToHaveExactTextContent("draft").ToHaveTextContent("missing").ToBeVisible()
	domtest.ExpectNone(r, b)
	if r.failures != 4 || r.fatals != 0 {
		t.Errorf("errors=%d fatals=%d", r.failures, r.fatals)
	}
}

func TestScreen(t *testing.T) {
	doc := gfx.NewDocument()
	button := element.Button("Submit").WithAccessibleLabel("Save")
	button.SetID("save")
	doc.Body().AppendChild(button)
	overlay := element.NewDialog(doc)
	doc.Body().AppendChild(overlay)
	overlay.Show()
	s := domtest.ForDocument(doc, nil).Bind(t)
	if s.GetByRole(dom.RoleDialog, "") != overlay || s.Within(button).QueryByID("other") != nil {
		t.Error("incorrect query scope")
	}
	for _, el := range []dom.Element{
		s.GetByRole(dom.RoleButton, "Save"), s.GetByLabelText("Save"),
		s.GetByText("Submit"), s.GetByID("save"),
	} {
		if el != button {
			t.Errorf("got %T, want button", el)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.FindByID(ctx, "missing"); !errors.Is(err, context.Canceled) {
		t.Errorf("FindByID error = %v", err)
	}
	if els, err := s.FindAllByRole(ctx, dom.RoleButton, ""); err != nil || len(els) != 1 {
		t.Errorf("found %d buttons, error %v", len(els), err)
	}
	r := &reports{TB: t}
	s.Bind(r).GetByLabelText("missing")
	if r.fatals != 1 {
		t.Errorf("got %d fatal reports, want 1", r.fatals)
	}
}
