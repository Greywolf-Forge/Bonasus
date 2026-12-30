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
	root, mod, load, notices, renderer string
	check, version, offline            bool
}

const defaultRenderer = "vulkan"

func (o *options) bindGame(f *flag.FlagSet) {
	f.BoolVar(&o.offline, "offline", false, "tylko pliki lokalne, bez katalogu i aktualizacji")
	f.StringVar(&o.mod, "mod", "", "nazwa katalogu moda w Mods")
	f.Func("renderer", "wybierz vulkan (domyślnie) lub opengl", func(value string) error {
		switch value {
		case "vulkan", "opengl":
			o.renderer = value
			return nil
		default:
			return errors.New("oczekiwano vulkan lub opengl")
		}
	})
}

func parse(args []string, out io.Writer) (options, error) {
	var o options
	f := flag.NewFlagSet("Bonasus", flag.ContinueOnError)
	f.SetOutput(out)
	f.Usage = func() {
		fmt.Fprintln(out, "Umieść plik wykonywalny Bonasusa obok Civ4BeyondSword.exe i uruchom bez parametrów.")
		f.PrintDefaults()
	}
	f.StringVar(&o.root, "civ4", os.Getenv("X5_CIV4_ROOT"), "katalog Civilization IV zawierający Beyond the Sword")
	o.bindGame(f)
	f.StringVar(&o.load, "load", "", "plik zapisu do wczytania")
	f.StringVar(&o.notices, "notices", "", "nowy katalog na informacje o składnikach i licencjach")
	f.BoolVar(&o.check, "check", false, "sprawdź instalację, adapter i GameCore bez okna gry")
	f.BoolVar(&o.version, "version", false, "pokaż wersję")
	if err := f.Parse(args); err != nil {
		return o, err
	}

	if f.NArg() != 0 || o.check && (o.load != "" || o.renderer != "") ||
		(o.version || o.notices != "") && f.NFlag() != 1 {
		return o, errors.New("nieprawidłowe parametry, zobacz --help")
	}
	if o.renderer == "" {
		o.renderer = defaultRenderer
	}
	return o, nil
}
