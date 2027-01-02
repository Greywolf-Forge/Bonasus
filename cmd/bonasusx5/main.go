package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/portable"
	"bonasusx5/internal/silvestris"
)

type campaignEntry struct {
	frameOutput *os.Root
	snapshot    []byte
	statistics  *saveInitDisplay
	returnMenu  func(target, choice string) error
}

var installedRun func(args []string, out io.Writer) error
var campaignRun func(args []string, out io.Writer, entry campaignEntry) error

func run(args []string, out io.Writer) error {
	if !silvestris.Valid() {
		return errors.New("BONASUS_RENDERER must be reference, optimized, gpu or silvestrisx2")
	}
	if installedRun != nil && len(args) > 0 && args[0] == "play-installed" {
		return installedRun(args[1:], out)
	}
	if campaignRun != nil && len(args) > 0 && (args[0] == "sdk-campaign" || args[0] == "sdk-tagged-init") {
		return campaignRun(args, out, campaignEntry{})
	}
	if len(args) > 0 {
		switch args[0] {
		case "civ4-root":
			return printInstallation(args[1:], out)
		case "check-installation":
			return checkInstallation(args[1:], out)
		case "play":
			return runPlay(args[1:], out)
		case "world-view":
			return runWorldView(args[1:], out)
		case "window-probe":
			return runWindow(args[1:], out)
		case "inspect-setup":
			return runCustomPreview(args[1:], out)
		case "inspect-scenario":
			return runScenarioPreview(args[1:], out)
		case "inspect-save":
			return inspectSave(args[1:], out)
		case "sdk-new-game", "sdk-map", "sdk-art", "sdk-globals", "sdk-define", "sdk-text", "sdk-types", "sdk-basic-infos", "sdk-options", "sdk-bootstrap", "sdk-pre-menu", "sdk-post-menu", "sdk-script":
			return runSDK(args[0], args[1:], out)
		}
	}
	if len(args) > 0 && args[0] == "--diagnostics" {
		return portable.Diagnostics(args, out, currentBuild().version)
	}
	if len(args) == 1 && (args[0] == "version" || args[0] == "--version" || args[0] == "-v") {
		b := currentBuild()
		fmt.Fprintf(out, "%s (%s, BTS 3.19) %s\n", b.displayVersion(), b.target, b.date)
		return nil
	}
	return errors.New("usage: bonasus version | -v | --diagnostics | civ4-root | check-installation | window-probe | play | world-view | inspect-save | sdk-new-game | sdk-map | sdk-art | sdk-globals | sdk-define | sdk-text | sdk-types | sdk-basic-infos | sdk-options | sdk-bootstrap | sdk-pre-menu | sdk-post-menu | sdk-script")
}

func main() {
	limitHeapGrowth()
	err := run(os.Args[1:], os.Stdout)

	err = errors.Join(err, nap.ProcessEffects().CloseSourceTextureErrors())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
