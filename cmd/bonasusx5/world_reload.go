//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"bonasusx5/internal/hostenv"
	"bonasusx5/internal/platform"
	"bonasusx5/internal/playwatch"
	"bonasusx5/internal/save"
)

const snapshotFDEnv = "BONASUSX5_LOAD_SNAPSHOT_FD"

type playLoader struct {
	frames                                       frameControls
	flags                                        *flag.FlagSet
	fileBudget, worldBudget                      int64
	provider, installation, mod, ini, saveOnExit string
}

func (o playLoader) documentsDirectory() string {
	if o.flags != nil {
		if f := o.flags.Lookup("documents-dir"); f != nil {
			return f.Value.String()
		}
	}
	return ""
}

type verifiedWorld struct {
	file                 *os.File
	path, mod, mapScript string
}

func (o playLoader) prepare(path string) (*verifiedWorld, error) {
	return o.prepareProfile(context.Background(), path)
}

func (o playLoader) prepareProfile(ctx context.Context, path string) (*verifiedWorld, error) {
	return o.prepareSelection(ctx, path, nil)
}

func (o playLoader) prepareSelection(ctx context.Context, path string, listed *campaignSave) (*verifiedWorld, error) {
	defer playwatch.File.Enter(playwatch.ReadSave).Leave()
	raw, info, e := o.selectedSnapshot(path, listed)
	if e != nil {
		return nil, e
	}
	if e = distinctSaveOnExit(info, o.saveOnExit); e != nil {
		return nil, e
	}
	header, e := save.ReadHeader(raw)
	if e != nil {
		return nil, e
	}
	mod, e := savedProfile(header)
	if e != nil {
		return nil, e
	}
	if listed != nil && !strings.EqualFold(mod, listed.mod) {
		return nil, errors.New("save no longer belongs to the selected campaign")
	}
	temp, e := platform.Temporary("bonasusx5-load")
	if e != nil {
		return nil, e
	}
	defer temp.Close()
	if _, e = temp.Write(raw); e != nil {
		return nil, e
	}

	ro, e := platform.ReadOnly(temp)
	if e != nil {
		return nil, e
	}
	check := exec.CommandContext(ctx, platform.Self(), o.checkArguments(mod)...)
	check.Env = hostenv.Child()
	check.ExtraFiles = []*os.File{ro}

	check.Stdout, check.Stderr = os.Stderr, os.Stderr
	metadata, e := runSaveReport(check, o.worldBudget)
	if e != nil {
		ro.Close()
		return nil, fmt.Errorf("verify %s: %w", path, e)
	}
	return &verifiedWorld{file: ro, path: path, mod: mod, mapScript: metadata.SDK.MapScript}, nil
}

func (o playLoader) checkArguments(mod string) []string {
	args := []string{"inspect-save", "--file", platform.VerifierInput, "--gamecore", o.provider, "--civ4-root", o.installation,
		"--mod", mod, "--ini", o.ini, "--file-budget", strconv.FormatInt(o.fileBudget, 10), "--world-budget", strconv.FormatInt(o.worldBudget, 10), "--restore-through", "statistics", "--play-profile"}
	if o.flags != nil {
		for _, name := range []string{"personal-dir", "documents-dir", "profile-file", "local-data-dir"} {
			if f := o.flags.Lookup(name); f != nil && f.Value.String() != "" {
				args = append(args, "--"+name, f.Value.String())
			}
		}
		o.flags.Visit(func(f *flag.Flag) {
			if f.Name == "language" {
				args = append(args, "--language="+f.Value.String())
			}
		})
	}
	return args
}

func (s *menuStart) readSave(path string, budget int64) ([]byte, os.FileInfo, error) {
	if s != nil && s.snapshot != nil {
		if s.snapshot.path != path {
			return nil, nil, errors.New("selected load differs from verified save")
		}
		return snapshotFile(s.snapshot.file, budget)
	}
	value, ok := os.LookupEnv(snapshotFDEnv)
	if !ok {
		return snapshotSave(path, budget)
	}
	os.Unsetenv(snapshotFDEnv)
	fd, e := strconv.Atoi(value)
	if e != nil || fd < 3 {
		return nil, nil, errors.New("invalid inherited BTS snapshot descriptor")
	}
	file := os.NewFile(uintptr(fd), "BTS load snapshot")
	if file == nil {
		return nil, nil, errors.New("missing inherited BTS snapshot")
	}
	defer file.Close()
	return snapshotFile(file, budget)
}

type worldTransition struct {
	loader playLoader
	next   *verifiedWorld
}

func (t *worldTransition) Error() string { return "leave the current world" }
func (b *worldLink) transition() *worldTransition {
	if b.files.next == nil && !b.returnMenu {
		return nil
	}
	return &worldTransition{b.files.loader, b.files.next}
}

func (t *worldTransition) staysMounted() bool {
	return t != nil && (t.next == nil || strings.EqualFold(t.loader.mod, t.next.mod))
}

func residentTransition(err error) *worldTransition {
	var t *worldTransition
	if !errors.As(err, &t) || !t.staysMounted() || !onlyErrorCause(err, t) {
		return nil
	}
	return t
}

func completeWorldTransition(err error) error {
	var change *menuProfileChange
	if errors.As(err, &change) {
		if change.save != nil {
			defer change.save.Close()
		}
		if !onlyErrorCause(err, change) {
			return err
		}
		return change.replace()
	}
	var transition *worldTransition
	if !errors.As(err, &transition) {
		return err
	}
	if transition.next != nil {
		defer transition.next.file.Close()
	}
	if !onlyErrorCause(err, transition) {
		return err
	}
	return transition.loader.replace(transition.next)
}
func onlyErrorCause(err, transition error) bool {

	var clean func(error) bool
	clean = func(e error) bool {
		switch v := e.(type) {
		case interface{ Unwrap() []error }:
			if len(v.Unwrap()) == 0 {
				return false
			}
			for _, cause := range v.Unwrap() {
				if !clean(cause) {
					return false
				}
			}
			return true
		case interface{ Unwrap() error }:
			return clean(v.Unwrap())
		default:
			return e == transition
		}
	}
	return clean(err)
}
func (o playLoader) nextArgs(next *verifiedWorld) []string {
	args := []string{os.Args[0], "play"}
	if next != nil {
		args = append(args, "--load", next.path, "--mod="+next.mod)
	} else if o.mod != "" && !flagSetExplicitly(o.flags, "mod") {
		args = append(args, "--mod="+o.mod)
	}
	o.flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "load", "map", "setup", "scenario", "scenario-slot":
			return
		case "mod":
			if next != nil {
				return
			}
		}
		args = append(args, "--"+f.Name+"="+f.Value.String())
	})
	return args
}
func (o playLoader) replace(next *verifiedWorld) error {
	args := o.nextArgs(next)
	if next == nil {
		fmt.Fprintln(os.Stderr, "Returning to main menu")
		return platform.Replace(args, append(hostenv.Child(), returnToMainEnv+"=1"), nil)
	}
	fmt.Fprintf(os.Stderr, "Loading verified game %s\n", next.path)
	return platform.Replace(args, hostenv.Child(), map[string]*os.File{snapshotFDEnv: next.file})
}
