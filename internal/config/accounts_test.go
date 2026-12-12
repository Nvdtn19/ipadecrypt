package config

import (
	"errors"
	"path/filepath"
	"testing"
)

func testAccount(email, dsid string) Account {
	return Account{
		Apple:      Apple{Email: email, DirectoryServicesIdentifier: dsid, StoreFront: "143441"},
		TestFlight: TestFlight{SessionID: "s-" + dsid, AccountID: "a-" + dsid},
	}
}

func testConfig(t *testing.T) *Config {
	t.Helper()

	cfg := New(filepath.Join(t.TempDir(), "config.json"))
	a, b, c := testAccount("a@example.com", "1"), testAccount("b@example.com", "2"), testAccount("c@example.com", "3")
	cfg.Apple, cfg.TestFlight = a.Apple, a.TestFlight
	cfg.Accounts = []Account{b, c}

	return cfg
}

func reload(t *testing.T, cfg *Config) *Config {
	t.Helper()

	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}

	out, err := Load(cfg.path)
	if err != nil {
		t.Fatal(err)
	}

	return out
}

func TestUseAccountSwapsAndPersists(t *testing.T) {
	cfg := testConfig(t)

	if err := cfg.UseAccount("B@EXAMPLE.COM"); err != nil {
		t.Fatal(err)
	}

	if cfg.Apple.Email != "b@example.com" || cfg.TestFlight.SessionID != "s-2" {
		t.Fatalf("current = %+v / %+v", cfg.Apple, cfg.TestFlight)
	}

	got := reload(t, cfg)
	if got.Apple.Email != "b@example.com" || len(got.Accounts) != 2 {
		t.Fatalf("reloaded = %+v, %d others", got.Apple, len(got.Accounts))
	}

	if err := got.UseAccount("1"); err != nil { // by DSID
		t.Fatal(err)
	}

	if got.Apple.Email != "a@example.com" || got.TestFlight.SessionID != "s-1" {
		t.Fatalf("switch back = %+v", got.Apple)
	}
}

func TestUseAccountNotFound(t *testing.T) {
	cfg := testConfig(t)

	if err := cfg.UseAccount("nobody@example.com"); !errors.Is(err, ErrAccountNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestSelectAccountIsPerRun(t *testing.T) {
	cfg := testConfig(t)

	if err := cfg.SelectAccount("c@example.com"); err != nil {
		t.Fatal(err)
	}

	if cfg.Apple.Email != "c@example.com" {
		t.Fatalf("in use = %s", cfg.Apple.Email)
	}

	// A session update made during the run is saved on that account, while
	// the saved active account stays the original.
	cfg.TestFlight.SessionID = "refreshed"

	got := reload(t, cfg)
	if got.Apple.Email != "a@example.com" {
		t.Fatalf("active after override = %s", got.Apple.Email)
	}

	if len(got.Accounts) != 2 {
		t.Fatalf("others = %d", len(got.Accounts))
	}

	for _, a := range got.Accounts {
		if a.Apple.Email == "c@example.com" && a.TestFlight.SessionID != "refreshed" {
			t.Fatalf("override session not saved: %+v", a.TestFlight)
		}
	}
}

func TestSelectAccountKeepsStoreFrontOverride(t *testing.T) {
	cfg := testConfig(t)
	cfg.Apple.StoreFrontOverride = "143444"

	if err := cfg.SelectAccount("b@example.com"); err != nil {
		t.Fatal(err)
	}

	if cfg.Apple.StoreFrontOverride != "143444" {
		t.Fatal("override lost on account switch")
	}
}

func TestRemoveAccount(t *testing.T) {
	cfg := testConfig(t)

	if _, err := cfg.RemoveAccount("c@example.com"); err != nil {
		t.Fatal(err)
	}

	if len(cfg.Accounts) != 1 {
		t.Fatalf("others = %d", len(cfg.Accounts))
	}

	removed, err := cfg.RemoveAccount("a@example.com") // active: next is promoted
	if err != nil {
		t.Fatal(err)
	}

	if removed.Email != "a@example.com" || cfg.Apple.Email != "b@example.com" || len(cfg.Accounts) != 0 {
		t.Fatalf("after removing active: current=%s others=%d", cfg.Apple.Email, len(cfg.Accounts))
	}

	if _, err := cfg.RemoveAccount("b@example.com"); err != nil {
		t.Fatal(err)
	}

	if cfg.Apple.Email != "" || len(cfg.AccountList()) != 0 {
		t.Fatal("expected no accounts left")
	}
}

func TestStashCurrentThenAdd(t *testing.T) {
	cfg := testConfig(t)

	if err := cfg.StashCurrent(); err != nil {
		t.Fatal(err)
	}

	if cfg.Apple.Email != "" || len(cfg.Accounts) != 3 {
		t.Fatalf("after stash: current=%q others=%d", cfg.Apple.Email, len(cfg.Accounts))
	}

	cfg.Apple = Apple{Email: "d@example.com", DirectoryServicesIdentifier: "4", CookieFile: NewCookieFileName("d@example.com")}

	list := cfg.AccountList()
	if len(list) != 4 || !list[0].Active || list[0].Email != "d@example.com" {
		t.Fatalf("list = %+v", list)
	}
}

func TestCacheScopeAndCookieFile(t *testing.T) {
	if (Apple{DirectoryServicesIdentifier: "1"}).CacheScope() != "" {
		t.Fatal("primary account must keep the shared cache")
	}

	added := Apple{DirectoryServicesIdentifier: "42", CookieFile: NewCookieFileName("x@example.com")}
	if added.CacheScope() != "42" {
		t.Fatalf("scope = %q", added.CacheScope())
	}

	if NewCookieFileName("X@Example.com ") != NewCookieFileName("x@example.com") {
		t.Fatal("cookie file name must be case/space-insensitive")
	}
}
