//go:build bts319 && (libgodot || x5modules) && linux && amd64 && cgo

package main

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"bonasusx5/internal/platform"
	"bonasusx5/internal/save"
)

type campaignMenuRequest struct{ mod, choice string }

func (*campaignMenuRequest) Error() string { return "return to the original menu profile" }

var checkCampaignHost func() error

const requestedMenu = "menu-selection"
const returnToMainEnv = "BONASUSX5_RETURN_TO_MAIN"
const customScenarioStage = 12

func menuDestination(choice string) string {
	if choice == "" {
		return "1"
	}
	return choice
}

func scenarioStage(choice string) int {
	page, key, ok := strings.Cut(choice, ":")
	if !ok || len(key) != 64 {
		return 0
	}
	if _, err := hex.DecodeString(key); err != nil {
		return 0
	}
	switch page {
	case "2":
		return 2
	case "5":
		return 5
	case "12":
		return customScenarioStage
	}
	return 0
}

func requestMenu(dir, mod, choice string) error {
	f, err := os.OpenFile(filepath.Join(dir, requestedMenu), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if choice != "" {
		mod += "\n" + choice
	}
	_, err = f.WriteString(mod)
	return errors.Join(err, f.Close())
}

func readMenuRequest(dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	defer root.Close()
	f, err := platform.OpenNoFollow(root, requestedMenu)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	const limit = 255 + 1 + 3 + 64
	if !info.Mode().IsRegular() || info.Size() > limit {
		return errors.New("invalid menu request")
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return err
	}
	mod, choice, resume := strings.Cut(string(b), "\n")
	name, err := save.ModName(mod)
	if err != nil || name != mod || len(mod) > 255 || int64(len(b)) != info.Size() ||
		resume && (mod == "" || scenarioStage(choice) == 0) {
		return fmt.Errorf("invalid requested menu %q", b)
	}
	return &campaignMenuRequest{mod: name, choice: choice}
}
