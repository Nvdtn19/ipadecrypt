package main

import (
	"errors"
	"os"
	"strings"

	"github.com/londek/ipadecrypt/internal/config"
	"github.com/londek/ipadecrypt/internal/tui"
	"github.com/spf13/cobra"
)

func accountListHandler(cmd *cobra.Command, args []string) {
	cfg, _, err := loadConfigRaw(rootDirOverride)
	if err != nil {
		tui.Err("%v", err)
		return
	}

	accounts := cfg.AccountList()
	if len(accounts) == 0 {
		tui.Info("no accounts saved; run `ipadecrypt bootstrap` or `ipadecrypt auth login`")
		return
	}

	for _, a := range accounts {
		marker := " "
		if a.Active {
			marker = "*"
		}

		tui.Bullet("%s %s  (dsid %s, storefront %s)", marker, redact(a.Email), redact(a.DSID), redact(a.StoreFront))
	}

	tui.Info("* = active account. Switch with `ipadecrypt auth use <email|dsid>`, or per run with --auth")
}

func accountUseHandler(cmd *cobra.Command, args []string) {
	cfg, paths, err := loadConfigRaw(rootDirOverride)
	if err != nil {
		tui.Err("%v", err)
		return
	}

	if err := cfg.UseAccount(args[0]); err != nil {
		accountErr(err, args[0])
		return
	}

	if err := cfg.Save(); err != nil {
		tui.Err("save config: %v", err)
		return
	}

	tui.OK("active account: %s", redact(cfg.Apple.Email))

	if !credentialCached(paths, cfg.Apple.DirectoryServicesIdentifier, false) {
		tui.Warn("no decryption credential cached for this account yet")
		tui.Info("run `ipadecrypt bootstrap` to mint it (one-time, needs your jailbroken device)")
	}
}

func accountAddHandler(cmd *cobra.Command, args []string) {
	cfg, paths, err := loadConfigRaw(rootDirOverride)
	if err != nil {
		tui.Err("%v", err)
		return
	}

	s, err := tui.Prompt("Apple ID email")
	if err != nil {
		return
	}

	email := strings.TrimSpace(s)
	if email == "" {
		tui.Err("no email entered")
		return
	}

	if cfg.HasAccount(email) {
		tui.Err("%s is already saved; use `ipadecrypt auth use %s`", redact(email), redact(email))
		return
	}

	// The new account gets its own cookie jar so sessions never mix. The
	// current account is only saved aside once the new sign-in succeeds
	// (bootstrapSignIn saves the config on success).
	if err := cfg.StashCurrent(); err != nil {
		tui.Err("%v", err)
		return
	}

	cfg.Apple = config.Apple{Email: email, CookieFile: config.NewCookieFileName(email)}

	tui.Step(1, 2, "Sign in to the App Store")

	account, err := bootstrapSignIn(cfg, paths)
	if err != nil {
		tui.Err("%v", err)
		return
	}

	if account == nil {
		return
	}

	tui.Step(2, 2, "Mint the decryption credential for this account (one-time)")

	dsid := cfg.Apple.DirectoryServicesIdentifier
	if dsid == "" {
		tui.Err("sign-in did not return an account identifier; cannot mint")
		return
	}

	if !ensureCredential(cfg, paths, dsid, false) {
		tui.Info("the account is saved and active; re-run `ipadecrypt bootstrap` to finish minting")
		return
	}

	tui.Spacer()
	tui.OK("added %s and made it the active account", redact(cfg.Apple.Email))
	tui.Info("run `ipadecrypt bootstrap testflight` to also sign this account in to TestFlight")
}

func accountRemoveHandler(cmd *cobra.Command, args []string) {
	cfg, paths, err := loadConfigRaw(rootDirOverride)
	if err != nil {
		tui.Err("%v", err)
		return
	}

	removed, err := cfg.RemoveAccount(args[0])
	if err != nil {
		accountErr(err, args[0])
		return
	}

	if err := cfg.Save(); err != nil {
		tui.Err("save config: %v", err)
		return
	}

	if removed.CookieFile != "" {
		if err := os.Remove(paths.CookiesFile(removed.CookieFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
			tui.Warn("could not delete cookie jar: %v", err)
		}
	}

	tui.OK("removed %s", redact(removed.Email))

	if accountRevokeKeepData {
		tui.Info("its cached decryption credential and downloaded IPAs were kept; re-adding the account reuses them")
	} else {
		if err := paths.PurgeAccount(removed.DirectoryServicesIdentifier, removed.CookieFile != ""); err != nil {
			tui.Warn("could not delete all cached data: %v", err)
		} else {
			tui.OK("deleted its cached decryption credentials and downloads (pass --keep-data to keep them)")
		}

		if removed.CookieFile == "" {
			tui.Info("IPAs downloaded before multi-account support share one cache and were not deleted")
		}
	}

	if cfg.Apple.Email != "" {
		tui.Info("active account: %s", redact(cfg.Apple.Email))
	} else {
		tui.Info("no accounts left; run `ipadecrypt bootstrap` or `ipadecrypt auth login`")
	}
}

func accountErr(err error, key string) {
	if errors.Is(err, config.ErrAccountNotFound) {
		tui.Err("no saved account matches %q (see `ipadecrypt auth info`)", key)
		return
	}

	tui.Err("%v", err)
}
