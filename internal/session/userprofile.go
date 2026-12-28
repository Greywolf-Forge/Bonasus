//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "basic.h"
*/
import "C"
import (
	"errors"
	"io"
	"os"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/userprofile"
)

func ReadUserProfile(p gamecore.Provider, source io.Reader) (*userprofile.Profile, error) {
	if p.Handle == nil || p.Base == nil || source == nil {
		return nil, errors.New("profile requires live SDK and PFL source")
	}
	players, graphics, err := loadedOptionCounts(p)
	if err != nil {
		return nil, err
	}
	var selection *userprofile.Selection
	if file, ok := source.(*os.File); ok {
		selection, err = userprofile.SelectedFile(file)
		if err != nil {
			return nil, err
		}
	}
	profile, err := userprofile.Read(source, players, graphics)
	if err != nil {
		return nil, err
	}
	profile.Selection = selection
	return profile, nil
}

func loadedOptionCounts(p gamecore.Provider) (int, int, error) {
	var counts [2]C.int32_t
	var failure C.x5_failure
	if C.x5_option_counts_v1(p.Handle, p.Base, &counts[0], &failure) == 0 {
		return 0, 0, errors.New(C.GoString(&failure.text[0]))
	}
	return int(counts[0]), int(counts[1]), nil
}

func ProfileDisplaySize(source io.Reader) (int32, int32, error) {
	profile, e := ReadStartupProfile(source)
	if e != nil {
		return 0, 0, e
	}
	return profile.Width, profile.Height, nil
}

func startupSchema() (int, int, error) {
	if !gamecore.ProfileAdapterReady() {
		return 0, 0, errors.New("PFL schema requires a selected SDK adapter")
	}
	var counts [2]C.int32_t
	C.x5_pfl_schema_v1(&counts[0])
	return int(counts[0]), int(counts[1]), nil
}

func ReadStartupProfile(source io.Reader) (*userprofile.Profile, error) {
	player, graphics, err := startupSchema()
	if err != nil {
		return nil, err
	}
	return userprofile.Read(source, player, graphics)
}

func InitialUserProfile(provider string, catalog *assets.Catalog) ([]byte, error) {
	opts, err := LoadOptions(provider, catalog)
	if err != nil {
		return nil, err
	}
	player, graphics, err := startupSchema()
	if err != nil {
		return nil, err
	}
	if player != len(opts.Player) || graphics < 0 || graphics > len(opts.Graphics) {
		return nil, errors.New("initial profile options differ from active SDK schema")
	}
	return userprofile.InitialRecord(optionDefaults(opts.Player), optionDefaults(opts.Graphics[:graphics]))
}
