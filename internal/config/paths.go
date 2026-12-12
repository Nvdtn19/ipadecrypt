package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type Paths struct {
	Root     string
	cacheDir string
}

func NewPaths(root string) (*Paths, error) {
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("home dir: %w", err)
		}

		root = filepath.Join(home, ".ipadecrypt")
	}

	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("mkdir %s: %w", root, err)
	}

	return &Paths{Root: root}, nil
}

func (p *Paths) ConfigPath() string {
	return filepath.Join(p.Root, "config.json")
}

func (p *Paths) CacheDir() (string, error) {
	if p.cacheDir != "" {
		return p.ensure(p.cacheDir)
	}

	return p.ensure(filepath.Join(p.Root, "cache"))
}

// CookiesFile returns the cookie jar path for an account's CookieFile name;
// an empty name is the original shared jar.
func (p *Paths) CookiesFile(name string) string {
	if name == "" {
		name = "cookies"
	}

	return filepath.Join(p.Root, filepath.Base(name))
}

// CachedEncryptedIPA returns the cache path of a downloaded encrypted IPA.
// scope is the owning account's Apple.CacheScope(): "" for the original
// shared cache, otherwise a per-account directory.
func (p *Paths) CachedEncryptedIPA(bundleID string, version string, scope string) (string, error) {
	dir, err := p.CacheDir()
	if err != nil {
		return "", err
	}

	if scope != "" {
		token := sanitizeDSID(scope)
		if token == "" {
			return "", fmt.Errorf("invalid account identifier %q", scope)
		}

		dir, err = p.ensure(filepath.Join(dir, "accounts", token))
		if err != nil {
			return "", err
		}
	}

	return filepath.Join(dir, fmt.Sprintf("%s_%s.ipa", bundleID, version)), nil
}

func (p *Paths) CachedTestFlightIPA(dsid, version string, appID, buildID int64) (string, error) {
	if !validCacheComponent(dsid) || !validCacheComponent(version) || appID <= 0 || buildID <= 0 {
		return "", fmt.Errorf("invalid TestFlight cache identity")
	}

	dir, err := p.CacheDir()
	if err != nil {
		return "", err
	}

	dir, err = p.ensure(filepath.Join(dir, "testflight", "accounts", dsid, fmt.Sprint(appID), version, fmt.Sprint(buildID)))
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, "package.ipa"), nil
}

func validCacheComponent(value string) bool {
	if value == "" || value == "." || value == ".." {
		return false
	}

	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			c == '.' || c == '_' || c == '-' {
			continue
		}

		return false
	}

	return true
}

func (p *Paths) VersionsCacheFile(bundleID string) (string, error) {
	dir, err := p.CacheDir()
	if err != nil {
		return "", err
	}

	versionsDir, err := p.ensure(filepath.Join(dir, "versions"))
	if err != nil {
		return "", err
	}

	return filepath.Join(versionsDir, bundleID+".json"), nil
}

// CredentialPath returns the on-disk path of the cached 16-byte FairPlay
// credential for the given account DSID; arcade selects the account's Apple
// Arcade credential. The DSID is sanitized to a bare token so it can never
// escape the credentials directory.
func (p *Paths) CredentialPath(dsid string, arcade bool) (string, error) {
	token := sanitizeDSID(dsid)
	if token == "" {
		return "", fmt.Errorf("invalid account identifier %q", dsid)
	}

	dir, err := p.ensure(filepath.Join(p.Root, "credentials"))
	if err != nil {
		return "", err
	}

	if arcade {
		return filepath.Join(dir, token+".arcade.bin"), nil
	}

	return filepath.Join(dir, token+".bin"), nil
}

func sanitizeDSID(dsid string) string {
	var b []byte

	for i := 0; i < len(dsid); i++ {
		c := dsid[i]
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '-' || c == '_' {
			b = append(b, c)
		}
	}

	return string(b)
}

func (p *Paths) VersionsLog() (string, error) {
	logDir, err := p.ensure(filepath.Join(p.Root, "logs"))
	if err != nil {
		return "", err
	}

	return filepath.Join(logDir, "versions.log"), nil
}

func (p *Paths) ensure(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("mkdir %s: %w", dir, err)
	}

	return dir, nil
}

// PurgeAccount deletes everything cached for an account: its minted FairPlay
// credentials and its TestFlight downloads, plus its own encrypted-IPA cache
// when scopedCache is set. The original account's IPAs live in a cache shared
// by bundle ID and version and cannot be attributed to it, so they stay.
func (p *Paths) PurgeAccount(dsid string, scopedCache bool) error {
	token := sanitizeDSID(dsid)
	if token == "" {
		return nil
	}

	var errs []error

	for _, arcade := range []bool{false, true} {
		path, err := p.CredentialPath(dsid, arcade)
		if err != nil {
			errs = append(errs, err)
			continue
		}

		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}

	dir, err := p.CacheDir()
	if err != nil {
		return errors.Join(append(errs, err)...)
	}

	if scopedCache {
		if err := os.RemoveAll(filepath.Join(dir, "accounts", token)); err != nil {
			errs = append(errs, err)
		}
	}

	if validCacheComponent(dsid) {
		if err := os.RemoveAll(filepath.Join(dir, "testflight", "accounts", dsid)); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// PurgeAccountData deletes everything cached for one account: its decryption
// credentials, its per-account encrypted-IPA cache and its TestFlight
// downloads. cacheScope is the account's Apple.CacheScope(); the original
// shared IPA cache ("" scope) cannot be attributed to one account and is left
// alone. Missing files are not an error.
func (p *Paths) PurgeAccountData(dsid, cacheScope string) error {
	if dsid == "" {
		return nil
	}

	var targets []string

	for _, arcade := range []bool{false, true} {
		path, err := p.CredentialPath(dsid, arcade)
		if err != nil {
			return err
		}

		targets = append(targets, path)
	}

	cache, err := p.CacheDir()
	if err != nil {
		return err
	}

	if token := sanitizeDSID(cacheScope); token != "" {
		targets = append(targets, filepath.Join(cache, "accounts", token))
	}

	if validCacheComponent(dsid) {
		targets = append(targets, filepath.Join(cache, "testflight", "accounts", dsid))
	}

	for _, target := range targets {
		if err := os.RemoveAll(target); err != nil {
			return fmt.Errorf("remove %s: %w", target, err)
		}
	}

	return nil
}
