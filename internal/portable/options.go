// SPDX-License-Identifier: MIT

package portable

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

type options struct {
	root, mod, load, notices, renderer   string
	check, version, offline, diagnostics bool
}

const defaultRenderer = "vulkan"

func (o *options) bindGame(f *flag.FlagSet) {
	f.BoolVar(&o.offline, "offline", false, "use local files only, without the catalog or updates")
	f.StringVar(&o.mod, "mod", "", "name of the mod folder in Mods")
	f.Func("renderer", "choose vulkan (default) or opengl", func(value string) error {
		switch value {
		case "vulkan", "opengl":
			o.renderer = value
			return nil
		default:
			return errors.New("expected vulkan or opengl")
		}
	})
}

func parse(args []string, out io.Writer) (options, error) {
	var o options
	f := flag.NewFlagSet("Bonasus", flag.ContinueOnError)
	f.SetOutput(out)
	f.Usage = func() {
		fmt.Fprintln(out, "Place the Bonasus executable next to Civ4BeyondSword.exe and run it without arguments.")
		f.PrintDefaults()
	}
	f.StringVar(&o.root, "civ4", os.Getenv("X5_CIV4_ROOT"), "Civilization IV folder that contains Beyond the Sword")
	o.bindGame(f)
	f.StringVar(&o.load, "load", "", "save file to load")
	f.StringVar(&o.notices, "notices", "", "new folder for component and license notices")
	f.BoolVar(&o.check, "check", false, "check the installation, adapter and GameCore without opening the game")
	f.BoolVar(&o.version, "version", false, "show the version")
	f.BoolVar(&o.version, "v", false, "show the version")
	f.BoolVar(&o.diagnostics, "diagnostics", false, "show system information and the last recorded display without launching the game")
	if err := f.Parse(args); err != nil {
		return o, err
	}

	invalid := false
	f.Visit(func(v *flag.Flag) {
		switch v.Name {
		case "diagnostics", "version", "v":
			invalid = invalid || v.Value.String() != "true"
		case "offline", "renderer", "mod":
		default:
			invalid = invalid || o.diagnostics
		}
	})
	if invalid || f.NArg() != 0 || o.check && (o.load != "" || o.renderer != "") ||
		(o.version || o.notices != "") && f.NFlag() != 1 {
		return o, errors.New("invalid arguments, see --help")
	}
	if !o.diagnostics && o.renderer == "" {
		o.renderer = defaultRenderer
	}
	return o, nil
}
