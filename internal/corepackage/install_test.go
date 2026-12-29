// SPDX-License-Identifier: MIT

package corepackage

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/releasehttp"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func server(t *testing.T, get func(*http.Request) ([]byte, int)) {
	t.Helper()
	prev := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prev })
	http.DefaultTransport = roundTrip(func(req *http.Request) (*http.Response, error) {
		b, code := get(req)
		return &http.Response{StatusCode: code, Body: io.NopCloser(bytes.NewReader(b)), ContentLength: int64(len(b)), Request: req}, nil
	})
}

func fixture(t *testing.T) (record, Build, []byte) {
	t.Helper()
	lib := []byte("test GameCore")
	b := Build{"test1", checksum([]byte("retail")), checksum(lib)}
	p := profile{b.ID, "Test", "1.0", "build 1", adapterABI, []string{b.DLL}, "Authors", "See Notices"}
	a := archive{target: target{runtime.GOOS, runtime.GOARCH, "gc-9", b.Image}, SHA: checksum([]byte("zip")), Size: 42}
	return record{p, []archive{a}}, b, lib
}
func encoded(t *testing.T, obj any) []byte {
	t.Helper()
	data, err := json.Marshal(obj)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func catalog(t *testing.T, profiles ...record) []byte {
	t.Helper()
	return encoded(t, map[string]any{"schema": 1, "profiles": profiles})
}

func TestReleaseOrderAndAdmission(t *testing.T) {
	p, b, _ := fixture(t)
	old := p.Packages[0]
	newer := old
	newer.Release = "gc-10"
	newer.SHA = checksum([]byte("notice"))
	other := old
	other.Release = "gc-11"
	other.Image = checksum([]byte("another library"))
	for _, pkgs := range [][]archive{{old, newer, other}, {other, newer, old}} {
		p.Packages = pkgs
		idx, err := parseIndex(catalog(t, p))
		if err != nil {
			t.Fatal(err)
		}
		if _, a, ok := idx.find(b); !ok || a != newer {
			t.Fatalf("expected latest compatible archive, got %+v", a)
		}
	}
	for _, mutate := range []func(*record){
		func(p *record) { p.ID = "other" },
		func(p *record) { p.ABI++ },
		func(p *record) { p.DLLs = []string{checksum(nil)} },
		func(p *record) { p.Packages = []archive{} },
		func(p *record) { p.Packages[0].OS = "other" },
		func(p *record) { p.Packages[0].Arch = "other" },
		func(p *record) { p.Packages[0].Image = checksum(nil) },
	} {
		q, _, _ := fixture(t)
		mutate(&q)
		idx, err := parseIndex(catalog(t, q))
		if err != nil || idx.Available(b) {
			t.Fatalf("wrong profile matched %+v, %v", q, err)
		}
	}
	for _, mutate := range []func(*record){
		func(p *record) { p.ID = "../other" },
		func(p *record) { p.Packages = nil },
		func(p *record) { p.Packages[0].Release = "gc-01" },
		func(p *record) { p.Packages[0].Release = "../gc-1" },
		func(p *record) { p.Packages[0].SHA = "" },
		func(p *record) { p.Packages[0].Size = maxPackage + 1 },
		func(p *record) { p.Packages = append(p.Packages, p.Packages[0]) },
		func(p *record) { p.Packages = append(p.Packages, p.Packages[0]); p.Packages[1].Image = checksum(nil) },
	} {
		q, _, _ := fixture(t)
		mutate(&q)
		if _, err := parseIndex(catalog(t, q)); err == nil {
			t.Fatalf("accepted malformed index %+v", q)
		}
	}
	if _, err := parseIndex(catalog(t, p, p)); err == nil {
		t.Fatal("duplicate profile")
	}
}

type member struct {
	name string
	data []byte
}

func pack(t *testing.T, files ...member) []byte {
	t.Helper()
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	for _, f := range files {
		w, err := z.Create(f.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write(f.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestInstallAndKeepOlderVersions(t *testing.T) {
	p, b, lib := fixture(t)
	a := &p.Packages[0]
	doc := member{"GameCore.json", encoded(t, manifest{p.profile, a.target})}
	file := member{"Assets/" + assets.PackagedGameCoreName, lib}
	note := member{"Notices/Author (1).txt", []byte("source")}
	blob := pack(t, doc, file, note)
	a.Size = int64(len(blob))
	a.SHA = checksum(blob)
	home := filepath.Join(t.TempDir(), "Świat 私", "GameCores")
	path, err := b.Library(home)
	if err != nil {
		t.Fatal(err)
	}
	var urls []string
	server(t, func(req *http.Request) ([]byte, int) {
		urls = append(urls, req.URL.String())
		if req.URL.String() == indexURL {
			return catalog(t, p), 200
		}
		return blob, 200
	})
	idx, err := Fetch(t.Context())
	if err != nil || !idx.Available(b) {
		t.Fatal(err)
	}
	if err = idx.Install(t.Context(), home, b); err != nil {
		t.Fatal(err)
	}
	want := downloadURL + a.Release + "/" + b.ID + "-" + runtime.GOOS + "-" + runtime.GOARCH + ".zip"
	if len(urls) != 2 || urls[0] != indexURL || urls[1] != want {
		t.Fatal(urls)
	}
	keep, err := os.ReadFile(filepath.Join(filepath.Dir(path), "package.zip"))
	if err != nil || !bytes.Equal(keep, blob) {
		t.Fatal("missing notices", err)
	}
	if err = os.WriteFile(path, []byte("user library"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = idx.Install(t.Context(), home, b); err == nil {
		t.Fatal("overwrote user library")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "user library" {
		t.Fatal(err, string(got))
	}
	newBuild := b
	newBuild.Image = checksum([]byte("second"))
	path2, err := newBuild.Library(home)
	if err != nil || path2 == path {
		t.Fatal(err, path2)
	}
	if err = idx.Install(t.Context(), home, newBuild); err == nil || len(urls) != 3 {
		t.Fatal("unapproved download")
	}
	second := []byte("second")
	a.Image = newBuild.Image
	a.Release = "gc-10"
	file.data = second
	doc.data = encoded(t, manifest{p.profile, a.target})
	blob = pack(t, doc, file, note)
	a.Size = int64(len(blob))
	a.SHA = checksum(blob)
	idx, err = Fetch(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err = idx.Install(t.Context(), home, newBuild); err != nil {
		t.Fatal(err)
	}
	saved := filepath.Join(filepath.Dir(path2), "package.zip")
	before, err := os.Stat(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(path2); err != nil {
		t.Fatal(err)
	}
	if err = idx.Install(t.Context(), home, newBuild); err != nil {
		t.Fatal(err)
	}
	if after, err := os.Stat(saved); err != nil || !os.SameFile(before, after) {
		t.Fatal("repair replaced the existing ZIP", err)
	}
	for path, want := range map[string]string{path: "user library", path2: "second"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatal(path, err)
		}
	}
}

func TestInvalidDownloadsNeverInstalled(t *testing.T) {
	p, b, lib := fixture(t)
	a := &p.Packages[0]
	m := manifest{p.profile, a.target}
	doc := member{"GameCore.json", encoded(t, m)}
	file := member{"Assets/" + assets.PackagedGameCoreName, lib}
	note := member{"Notices/License.txt", []byte("fixture")}
	m.ABI++
	wrong := member{doc.name, encoded(t, m)}
	home := filepath.Join(t.TempDir(), "missing")
	var blob []byte
	server(t, func(req *http.Request) ([]byte, int) { return blob, 200 })
	good := pack(t, doc, file, note)
	for _, bad := range [][]byte{
		[]byte("bad zip"), pack(t, doc, file), pack(t, doc, file, note, note), pack(t, doc, file, note, member{"../bad", lib}),
		pack(t, doc, file, member{"Notices/secret.exe", lib}), pack(t, doc, member{file.name, []byte("different")}, note),
		pack(t, wrong, file, note), pack(t, doc, file, note, member{"notices/license.txt", lib}),
		pack(t, doc, file, member{note.name, make([]byte, maxIndex+1)}), good,
	} {
		blob = bad
		a.SHA = checksum(bad)
		a.Size = int64(len(bad))
		if bytes.Equal(bad, good) {
			a.SHA = checksum(nil)
		}
		idx, err := parseIndex(catalog(t, p))
		if err != nil {
			t.Fatal(err)
		}
		if err = idx.Install(t.Context(), home, b); err == nil {
			t.Fatal("accepted invalid package")
		}
		if _, err = os.Stat(home); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("wrote data on refusal", err)
		}
	}
}

func TestIndexFailureIsNotAnEmptyCatalog(t *testing.T) {
	for _, tc := range []struct {
		code int
		data string
	}{{404, ""}, {500, ""}, {200, "{}"}, {200, "<html>"}, {200, strings.Repeat("x", maxIndex+1)}} {
		server(t, func(req *http.Request) ([]byte, int) { return []byte(tc.data), tc.code })
		if idx, err := Fetch(t.Context()); idx != nil || err == nil {
			t.Fatal("false absence", tc.code)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := (Build{}).store(ctx, t.TempDir(), nil, nil, archive{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, address := range []string{"http://github.com/", "https://example.org/", "https://foo@github.com/", "https://github.com:9090/"} {
		req, _ := http.NewRequest(http.MethodGet, address, nil)
		if releasehttp.Redirect(req, nil) == nil {
			t.Fatal("redirect", address)
		}
	}
}
