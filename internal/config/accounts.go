package config

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ErrAccountNotFound is returned when no saved account matches a selector.
var ErrAccountNotFound = errors.New("account not found")

// Account is one saved Apple account profile: the App Store login plus the
// TestFlight session that belongs to it. Config.Apple/Config.TestFlight hold
// the account in use; Config.Accounts holds the other saved ones.
type Account struct {
	Apple      Apple      `json:"apple"`
	TestFlight TestFlight `json:"testFlight,omitzero"`
}

// AccountInfo is a display-only summary of a saved account.
type AccountInfo struct {
	Email      string
	DSID       string
	StoreFront string
	Active     bool
}

func (a Apple) empty() bool {
	return a.Email == "" && a.DirectoryServicesIdentifier == ""
}

// Matches reports whether key selects this account, by Apple ID email
// (case-insensitive) or by DSID.
func (a Apple) Matches(key string) bool {
	key = strings.TrimSpace(key)
	if key == "" {
		return false
	}

	return strings.EqualFold(a.Email, key) ||
		(a.DirectoryServicesIdentifier != "" && a.DirectoryServicesIdentifier == key)
}

// CacheScope returns the namespace for this account's encrypted-IPA cache.
// The account created before multi-account support keeps the original shared
// location (""); accounts added later get their own, since an encrypted IPA
// only decrypts with the credential of the account that downloaded it.
func (a Apple) CacheScope() string {
	if a.CookieFile == "" {
		return ""
	}

	return a.DirectoryServicesIdentifier
}

// NewCookieFileName returns the cookie jar file name for an added account.
// It lives next to the primary jar so the machine-signing state is shared.
func NewCookieFileName(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))

	return "cookies." + hex.EncodeToString(sum[:8])
}

func (c *Config) current() Account {
	return Account{Apple: c.Apple, TestFlight: c.TestFlight}
}

// setCurrent installs a as the account in use, keeping the per-run
// storefront override.
func (c *Config) setCurrent(a Account) {
	override := c.Apple.StoreFrontOverride

	c.Apple, c.TestFlight = a.Apple, a.TestFlight
	c.Apple.StoreFrontOverride = override
}

// persisted returns the account that is saved as active and the saved others.
// They differ from the in-use account only while a per-run override is
// active.
func (c *Config) persisted() (Account, []Account) {
	if c.home == nil {
		return c.current(), c.Accounts
	}

	others := slices.Clone(c.Accounts)
	others = append(others, c.current())

	return *c.home, others
}

// persistedView returns the copy of c that Save writes.
func (c *Config) persistedView() *Config {
	active, others := c.persisted()

	out := *c
	out.Apple, out.TestFlight = active.Apple, active.TestFlight
	out.Accounts = nil

	for _, a := range others {
		if !a.Apple.empty() {
			out.Accounts = append(out.Accounts, a)
		}
	}

	return &out
}

// AccountList lists the saved accounts, the active one first.
func (c *Config) AccountList() []AccountInfo {
	active, others := c.persisted()

	var out []AccountInfo

	add := func(a Account, isActive bool) {
		if a.Apple.empty() {
			return
		}

		out = append(out, AccountInfo{
			Email:      a.Apple.Email,
			DSID:       a.Apple.DirectoryServicesIdentifier,
			StoreFront: a.Apple.StoreFront,
			Active:     isActive,
		})
	}

	add(active, true)

	for _, a := range others {
		add(a, false)
	}

	return out
}

func (c *Config) findStored(key string) int {
	for i, a := range c.Accounts {
		if a.Apple.Matches(key) {
			return i
		}
	}

	return -1
}

// UseAccount makes key the saved active account. The previous one stays
// saved. Persist it with Save.
func (c *Config) UseAccount(key string) error {
	if c.home != nil {
		return errors.New("an account override is already active")
	}

	if c.Apple.Matches(key) {
		return nil
	}

	i := c.findStored(key)
	if i < 0 {
		return fmt.Errorf("%w: %q", ErrAccountNotFound, key)
	}

	target := c.Accounts[i]
	c.Accounts = slices.Delete(c.Accounts, i, i+1)

	if prev := c.current(); !prev.Apple.empty() {
		c.Accounts = append(c.Accounts, prev)
	}

	c.setCurrent(target)

	return nil
}

// SelectAccount uses key for this run only: later Saves keep recording the
// previously active account as active, while still saving any session
// updates made to the selected one.
func (c *Config) SelectAccount(key string) error {
	if c.home != nil {
		return errors.New("an account override is already active")
	}

	if c.Apple.Matches(key) {
		return nil
	}

	i := c.findStored(key)
	if i < 0 {
		return fmt.Errorf("%w: %q", ErrAccountNotFound, key)
	}

	target := c.Accounts[i]
	c.Accounts = slices.Delete(c.Accounts, i, i+1)

	prev := c.current()
	c.home = &prev

	c.setCurrent(target)

	return nil
}

// StashCurrent saves the account in use as a stored one and leaves an empty
// slot in use, ready for a new sign-in.
func (c *Config) StashCurrent() error {
	if c.home != nil {
		return errors.New("an account override is active")
	}

	if prev := c.current(); !prev.Apple.empty() {
		c.Accounts = append(c.Accounts, prev)
	}

	c.setCurrent(Account{})

	return nil
}

// RemoveAccount forgets a saved account and returns its Apple record. If it
// was the active one, the next saved account (if any) becomes active.
func (c *Config) RemoveAccount(key string) (Apple, error) {
	if c.home != nil {
		return Apple{}, errors.New("an account override is active")
	}

	if c.Apple.Matches(key) {
		removed := c.Apple

		if len(c.Accounts) > 0 {
			next := c.Accounts[0]
			c.Accounts = c.Accounts[1:]
			c.setCurrent(next)
		} else {
			c.setCurrent(Account{})
		}

		return removed, nil
	}

	i := c.findStored(key)
	if i < 0 {
		return Apple{}, fmt.Errorf("%w: %q", ErrAccountNotFound, key)
	}

	removed := c.Accounts[i].Apple
	c.Accounts = slices.Delete(c.Accounts, i, i+1)

	return removed, nil
}

// HasAccount reports whether key matches any saved account.
func (c *Config) HasAccount(key string) bool {
	return c.Apple.Matches(key) || c.findStored(key) >= 0 || (c.home != nil && c.home.Apple.Matches(key))
}
