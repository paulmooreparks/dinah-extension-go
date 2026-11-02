package extension

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvironmentDeclarationsAreValidatedAndSigned(t *testing.T) {
	root, key := packageFixture(t)
	m, err := ReadManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, names := range [][]string{{""}, {"HAS=VALUE"}, {"BAD\nNAME"}, {"1BAD"}, {"TOKEN", "token"}, {strings.Repeat("A", 129)}, make([]string, 65)} {
		m.Environment = names
		if err := m.Validate(); err == nil {
			t.Fatalf("accepted invalid environment declaration %q", names)
		}
	}
	m.Environment = []string{"EXTENSION_SERVICE_SECRET", "custom_path"}
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	write := func() {
		t.Helper()
		data, _ := json.Marshal(m)
		if err := os.WriteFile(filepath.Join(root, ManifestFile), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write()
	if m, err = Sign(root, key); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(root); err != nil {
		t.Fatal(err)
	}
	m.Environment = append(m.Environment, "ANOTHER_SECRET")
	write()
	if _, err := Verify(root); err == nil {
		t.Fatal("environment authority changed without invalidating the signature")
	}
}

func TestAbsentEnvironmentKeepsExistingSignedRepresentation(t *testing.T) {
	root, key := packageFixture(t)
	m, err := Sign(root, key)
	if err != nil {
		t.Fatal(err)
	}
	data, err := signedBytes(m)
	if err != nil || strings.Contains(string(data), `"environment"`) {
		t.Fatalf("absent declaration changes the signed representation: %v", err)
	}
	if _, err := Verify(root); err != nil {
		t.Fatal(err)
	}
}
