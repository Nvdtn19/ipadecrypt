package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCachedTestFlightIPA(t *testing.T) {
	paths, err := NewPaths(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	got, err := paths.CachedTestFlightIPA("100", "2.3.0", 42, 123456)
	if err != nil {
		t.Fatal(err)
	}

	wantSuffix := filepath.Join("cache", "testflight", "accounts", "100", "42", "2.3.0", "123456", "package.ipa")
	if filepath.Clean(got) != filepath.Join(paths.Root, wantSuffix) {
		t.Fatalf("path = %q", got)
	}

	for _, test := range []struct {
		dsid    string
		version string
		build   int64
	}{
		{dsid: "../escape", version: "2.3.0", build: 1},
		{dsid: "100", version: "../../escape", build: 1},
		{dsid: "100", version: "2.3.0", build: 0},
	} {
		if _, err := paths.CachedTestFlightIPA(test.dsid, test.version, 42, test.build); err == nil {
			t.Fatalf("accepted cache identity %#v", test)
		}
	}
}

func TestPurgeAccountData(t *testing.T) {
	p, err := NewPaths(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	std, _ := p.CredentialPath("42", false)
	arc, _ := p.CredentialPath("42", true)
	other, _ := p.CredentialPath("43", false)
	ipa, _ := p.CachedEncryptedIPA("com.x", "1.0", "42")
	shared, _ := p.CachedEncryptedIPA("com.x", "1.0", "")

	for _, f := range []string{std, arc, other, ipa, shared} {
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if err := p.PurgeAccountData("42", "42"); err != nil {
		t.Fatal(err)
	}

	for _, f := range []string{std, arc, ipa} {
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Fatalf("%s not removed", f)
		}
	}

	for _, f := range []string{other, shared} {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("%s should be kept: %v", f, err)
		}
	}

	if err := p.PurgeAccountData("42", "42"); err != nil {
		t.Fatalf("second purge: %v", err)
	}
}
