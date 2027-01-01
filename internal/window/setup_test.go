package window

import "testing"

func TestTheBringCardWarnsBeforeImport(t *testing.T) {
	p := newPerson(t)
	p.look()
	tt := p.window()
	const warning = "Only bring a setup you trust: Lodge can run code from it."
	text, ok := tt.Find(warning)
	if !ok {
		t.Fatalf("the window does not show %q", warning)
	}
	title, hasTitle := tt.Find("Bring your setup here")
	button, hasButton := tt.Find("Bring it here")
	if !hasTitle || !hasButton || text.Y < title.Y+title.H || text.Y+text.H > button.Y {
		t.Error("the warning is not between the bring card's title and button")
	}
}
