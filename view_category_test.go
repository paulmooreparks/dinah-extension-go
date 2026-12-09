package extension

import "testing"

// A view may say where the host lists it, from a fixed list. Declaring one
// needs 0.3.0, whatever else the manifest uses.
func TestAViewDeclaresItsCategory(t *testing.T) {
	root, _ := packageFixture(t)
	m, err := ReadManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Views) == 0 {
		t.Fatal("the fixture has no view")
	}
	m.Views[0].Category = "games"
	if err := m.Validate(); err != nil {
		t.Fatalf("a games view was refused: %v", err)
	}
	m.Permissions = append(m.Permissions, PermissionDataPrivate)
	if got := m.MinimumSDK(); got != "0.3.0" {
		t.Fatalf("a view with a category needs %q, want 0.3.0", got)
	}
	m.Views[0].Category = "invented"
	if err := m.Validate(); err == nil {
		t.Fatal("an unknown category was accepted")
	}
}
