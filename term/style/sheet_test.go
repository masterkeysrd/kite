package style

import "testing"

func TestStyleSheet_Create_ValidatesEntries(t *testing.T) {
	t.Run("ValidSheet", func(t *testing.T) {
		_, err := NewSheet(map[string]Style{
			"button": S().Display(DisplayFlex),
			"label":  S().Display(DisplayInline),
		})
		if err != nil {
			t.Errorf("NewSheet with valid styles returned error: %v", err)
		}
	})

	t.Run("EmptyKeyRejected", func(t *testing.T) {
		_, err := NewSheet(map[string]Style{
			"": S().Display(DisplayBlock),
		})
		if err == nil {
			t.Error("NewSheet with empty key must return an error")
		}
	})

	t.Run("NegativePaddingRejected", func(t *testing.T) {
		_, err := NewSheet(map[string]Style{
			"bad": S().Padding(-1),
		})
		if err == nil {
			t.Error("NewSheet with negative padding must return an error")
		}
	})

	t.Run("InvalidPseudoRuleRejected", func(t *testing.T) {
		_, err := NewSheet(map[string]Style{
			"badHover": S().Hover(S().Padding(-2)),
		})
		if err == nil {
			t.Error("NewSheet with invalid pseudo rule style must return an error")
		}
	})
}
