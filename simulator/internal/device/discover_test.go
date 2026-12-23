package device

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDiscover(t *testing.T) {
	root := t.TempDir()
	mk := func(name string, files ...string) {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}

	mk("ef-sim-temp-002", CertFileName, PrivateKeyFileName, RootCAFileName)
	mk("ef-sim-temp-001", CertFileName, PrivateKeyFileName, RootCAFileName)
	mk("incomplete", CertFileName)
	mk("random-dir", "notes.txt")

	got, err := Discover(root)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"ef-sim-temp-001", "ef-sim-temp-002"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Discover = %v, want %v", got, want)
	}

	if _, err := Discover(filepath.Join(root, "missing")); err == nil {
		t.Error("expected error for missing directory")
	}
}
