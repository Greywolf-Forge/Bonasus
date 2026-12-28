// SPDX-License-Identifier: MIT
package playerdata

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func TestPrivateDataLayout(t *testing.T) {
	current, err := Current()
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(current.Personal) || !filepath.IsAbs(current.Local) {
		t.Fatal(current)
	}
	t.Logf("known folders %q %q", current.Local, current.Personal)
	root := t.TempDir()
	l := layout(filepath.Join(root, "Dane ąę"), filepath.Join(root, "文档"))
	var calls atomic.Int32
	first := func() ([]byte, error) { calls.Add(1); return []byte("first"), nil }
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if err := l.Prepare(first); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("profile initialized %d times", calls.Load())
	}
	for _, path := range []string{l.Ini(), filepath.Join(l.Profiles(), "Default Profile.pfl")} {
		if err := os.WriteFile(path, []byte("selected"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := l.Prepare(first); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, []byte("selected")) {
			t.Fatal(path, string(got), err)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("existing player reseeded")
	}
}

func TestInterruptedStart(t *testing.T) {
	root := t.TempDir()
	l := layout(filepath.Join(root, "Local"), filepath.Join(root, "Docs"))
	failure := errors.New("provider failed")
	if err := l.Prepare(func() ([]byte, error) { return nil, failure }); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if _, err := os.Stat(l.Ini()); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	pfl := filepath.Join(l.Profiles(), "Default Profile.pfl")
	if err := os.WriteFile(pfl, nil, 0600); err != nil {
		t.Fatal(err)
	}
	noReset := func() ([]byte, error) { t.Fatal("existing profile overwritten"); return nil, nil }
	if err := l.Prepare(noReset); err == nil {
		t.Fatal("empty PFL accepted")
	}
	if err := os.WriteFile(pfl, []byte("retained"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := l.Prepare(noReset); err != nil {
		t.Fatal(err)
	}
	if err := publish(l.Ini(), []byte("collision")); err == nil {
		t.Fatal("occupied name replaced")
	}
	if b, err := os.ReadFile(l.Ini()); err != nil || string(b) != initialINI {
		t.Fatal(string(b), err)
	}
}
