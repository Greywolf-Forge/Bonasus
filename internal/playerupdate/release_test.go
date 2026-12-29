// SPDX-License-Identifier: MIT

package playerupdate

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestReleaseOrder(t *testing.T) {
	for _, bad := range []string{"", "dev", "01.02.03", "-1.0.0", "0.1.2-alpha\n", "../1.0.0", "0.1.3-alpha.01", "0.1.0-alpha1.15", "1.2.3-beta/fix"} {
		if _, ok := parse(bad); ok {
			t.Fatal(bad)
		}
	}
	var last version
	for _, s := range []string{"0.1.1-alpha", "0.1.2-alpha", "0.1.2-alpha.1", "0.1.2-beta", "0.1.2-rc2", "0.1.2-rc10", "0.1.2", "0.1.10-alpha", "0.11.0", "1.0.0"} {
		v, ok := parse(s)
		if !ok || !v.newer(last) || v.newer(v) || last.newer(v) {
			t.Fatal(s, last, v)
		}
		last = v
	}
}

type fetch func(*http.Request) (*http.Response, error)

func (f fetch) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func serve(t *testing.T, files map[string][]byte) *int {
	t.Helper()
	count := 0
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = fetch(func(req *http.Request) (*http.Response, error) {
		count++
		body, ok := files[req.URL.String()]
		if !ok || req.Method != "GET" || req.Header.Get("Authorization") != "" {
			return nil, errors.New("unexpected request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), Request: req}, nil
	})
	return &count
}

func fixture(t *testing.T, system string, extra string) []byte {
	var b bytes.Buffer
	note := []byte("notes")
	files := map[string][]byte{"Bonasus-LICENSE.txt": note, "THIRD-PARTY.txt": note, "README-EN.txt": note, "README-PL.txt": note}
	if extra != "" {
		files[extra] = note
	}
	if system == "windows" {
		files["Bonasus.exe"] = []byte("MZnew")
		z := zip.NewWriter(&b)
		for name, data := range files {
			w, err := z.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = w.Write(data); err != nil {
				t.Fatal(err)
			}
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
	} else {
		files["Bonasus"] = []byte("\x7fELFnew")
		g := gzip.NewWriter(&b)
		z := tar.NewWriter(g)
		for name, data := range files {
			if err := z.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: int64(len(data))}); err != nil {
				t.Fatal(err)
			}
			if _, err := z.Write(data); err != nil {
				t.Fatal(err)
			}
		}
		if err := errors.Join(z.Close(), g.Close()); err != nil {
			t.Fatal(err)
		}
	}
	return b.Bytes()
}
func TestArchiveBoundaries(t *testing.T) {
	for _, system := range []string{"linux", "windows"} {
		for _, extra := range []string{"", "../Bonasus", "C:/Bonasus.exe", "Bonus.dll", "assets/BTS.exe"} {
			var b bytes.Buffer
			err := unpack(fixture(t, system, extra), system, &b)
			if (err == nil) != (extra == "") || err == nil && !strings.HasSuffix(b.String(), "new") {
				t.Fatal(system, extra, err)
			}
		}
		if err := unpack([]byte("broken"), system, io.Discard); err == nil {
			t.Fatal("invalid archive")
		}
	}
}
func makeRelease(t *testing.T, system, v string, blob []byte) (record, map[string][]byte) {
	tag := "v" + v
	ext := ".tar.gz"
	if system == "windows" {
		ext = ".zip"
	}
	name := "Bonasus-" + v + "-" + system + "-x64" + ext
	sums := []byte(fmt.Sprintf("%x  %s\n", sha256.Sum256(blob), name))
	r := record{Tag: tag, Prerelease: strings.Contains(tag, "-")}
	files := map[string][]byte{}
	for file, data := range map[string][]byte{name: blob, "SHA256SUMS": sums} {
		url := downloads + tag + "/" + file
		r.Assets = append(r.Assets, asset{file, "uploaded", fmt.Sprintf("sha256:%x", sha256.Sum256(data)), url, int64(len(data))})
		files[url] = data
	}
	files[catalog+"?per_page=100&page=1"] = encode(t, []record{r})
	return r, files
}
func encode(t *testing.T, v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func TestPublicAlpha(t *testing.T) {
	for _, system := range []string{"linux", "windows"} {
		t.Run(system, func(t *testing.T) {
			r, files := makeRelease(t, system, "0.1.10-alpha", fixture(t, system, ""))
			key := catalog + "?per_page=100&page=1"
			files[key] = encode(t, []record{{Tag: "v1.0.0", Draft: true}, {Tag: "../v5.0.0"}, r, {Tag: "v0.1.9-alpha"}})
			n := serve(t, files)
			for _, base := range []string{"0.1.10-alpha", "0.1.11-alpha", "0.1.8"} {
				got, err := lookup(t.Context(), base, system)
				if got != nil || err != nil {
					t.Fatal(base, got, err)
				}
			}
			got, err := lookup(t.Context(), "v0.1.2-alpha", system)
			if err != nil || got.Version != "0.1.10-alpha" || *n != 4 {
				t.Fatal(got, err, *n)
			}
			files[key] = encode(t, make([]record, 100))
			files[catalog+"?per_page=100&page=2"] = encode(t, []record{r})
			if v, err := lookup(t.Context(), "0.1.2-alpha", system); err != nil || v == nil {
				t.Fatal(v, err)
			}
			for _, change := range []func(*asset){func(a *asset) { a.Size = 0 }, func(a *asset) { a.URL = "https://invalid.invalid/Bonasus" }, func(a *asset) { a.Digest = "" }} {
				bad := r
				bad.Assets = append([]asset(nil), r.Assets...)
				change(&bad.Assets[0])
				files[key] = encode(t, []record{bad})
				if _, err = lookup(t.Context(), "0.1.2-alpha", system); !errors.Is(err, ErrAssets) {
					t.Fatal(err)
				}
			}
			for _, body := range []string{"null", "[broken", "{}"} {
				files[key] = []byte(body)
				if _, err = lookup(t.Context(), "0.1.2-alpha", system); err == nil {
					t.Fatal(body)
				}
			}
		})
	}
}

func TestDownloadIntegrity(t *testing.T) {
	for _, step := range []string{"sums", "digest", "duplicate", "mismatch", "corrupt", "cancel"} {
		t.Run(step, func(t *testing.T) {
			data := fixture(t, runtime.GOOS, "")
			row, files := makeRelease(t, runtime.GOOS, "0.1.3-alpha", data)
			r, err := row.candidate(runtime.GOOS)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			if err = os.Mkdir(Directory(dir), 0700); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			sums := files[r.sums.URL]
			want := ErrIntegrity
			switch step {
			case "sums":
				files[r.sums.URL] = sums[1:]
			case "digest":
				r.sums.Digest = "sha256:" + strings.Repeat("0", 64)
			case "duplicate", "mismatch":
				if step == "duplicate" {
					sums = bytes.Repeat(sums, 2)
				} else {
					sums = []byte(strings.Repeat("0", 64) + "  " + r.archive.Name + "\n")
				}
				files[r.sums.URL] = sums
				r.sums.Size = int64(len(sums))
				r.sums.Digest = fmt.Sprintf("sha256:%x", sha256.Sum256(sums))
			case "corrupt":
				files[r.archive.URL][0] ^= 1
			case "cancel":
				cancel()
				want = context.Canceled
			}
			n := serve(t, files)
			var progress Progress
			if err = r.Download(ctx, dir, &progress); !errors.Is(err, want) {
				t.Fatal(err)
			}
			if step != "corrupt" && *n > 1 {
				t.Fatal("unexpected archive transfer")
			}
			if contents, e := os.ReadDir(Directory(dir)); e != nil || len(contents) != 0 {
				t.Fatal(contents, e)
			}
		})
	}
}

func TestPortableUpdateBoundary(t *testing.T) {
	dir := t.TempDir()
	n := serve(t, nil)
	if CanRequest(dir, "0.1.1-alpha") {
		t.Fatal("no launcher session")
	}
	if err := Run(t.Context(), dir, "", "dev", func() error {
		if CanRequest(dir, "dev") {
			t.Fatal("development build")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err = Run(t.Context(), dir, exe, "v0.1.1-alpha", func() error {
		if !CanRequest(dir, "0.1.1-alpha") || CanRequest(dir, "0.1.1-dev") {
			t.Fatal("invalid session")
		}
		return nil
	}); err != nil || *n != 0 {
		t.Fatal(err, *n)
	}
}

func TestUpdateTransaction(t *testing.T) {
	for _, trial := range []string{"offline", "cancel", "interrupted", "staged", "host error", "damaged", "forged", "version change", "launcher change", "prior backup", "apply"} {
		t.Run(trial, func(t *testing.T) {
			archive := fixture(t, runtime.GOOS, "")
			row, files := makeRelease(t, runtime.GOOS, "0.1.3-alpha", archive)
			requests := serve(t, files)
			dir := t.TempDir()
			exe := filepath.Join(t.TempDir(), "Bonasus.exe")
			put := func(path, value string) {
				if err := os.WriteFile(path, []byte(value), 0755); err != nil {
					t.Fatal(err)
				}
			}
			const version = "0.1.2-alpha"
			backup := exe + "." + version + ".bak"
			put(exe, "old")
			if trial == "prior backup" {
				put(backup, "mine")
			}
			start := func() error {
				if trial == "offline" {
					return nil
				}
				if trial == "forged" {
					put(filepath.Join(Directory(dir), "ready"), "url of another project")
					return nil
				}
				rel, err := Latest(t.Context(), version)
				if err != nil || rel == nil {
					t.Fatal(rel, err)
				}
				if trial == "cancel" {
					return nil
				}
				if trial == "interrupted" {
					files[rel.archive.URL] = archive[:len(archive)-1]
					if err = rel.Download(t.Context(), dir, nil); !errors.Is(err, ErrIntegrity) {
						t.Fatal(err)
					}
					return nil
				}
				if err = rel.Download(t.Context(), dir, nil); err != nil {
					t.Fatal(err)
				}
				if trial == "staged" {
					return nil
				}
				if err = rel.Request(dir); err != nil {
					t.Fatal(err)
				}
				switch trial {
				case "damaged":
					put(filepath.Join(Directory(dir), "archive"), "damaged")
				case "launcher change":
					put(exe, "another version")
				case "version change":
					row.Draft = true
					files[catalog+"?per_page=100&page=1"] = encode(t, []record{row})
				case "host error":
					return context.Canceled
				}
				return nil
			}
			err := Run(t.Context(), dir, exe, version, start)
			want := "old"
			valid := false
			switch trial {
			case "apply":
				want = map[string]string{"windows": "MZnew", "linux": "\x7fELFnew"}[runtime.GOOS]
				valid = true
			case "launcher change":
				want = "another version"
			case "offline", "cancel", "interrupted", "staged":
				valid = true
			}
			data, e := os.ReadFile(exe)
			if e != nil || string(data) != want || (err == nil) != valid {
				t.Fatal(err, e, string(data))
			}
			b, e := os.ReadFile(backup)
			switch trial {
			case "apply":
				if e != nil || string(b) != "old" {
					t.Fatal(e, string(b))
				}
			case "prior backup":
				if e != nil || string(b) != "mine" {
					t.Fatal(e, string(b))
				}
			default:
				if !os.IsNotExist(e) {
					t.Fatal(e)
				}
			}
			if trial == "offline" && *requests != 0 || trial == "cancel" && *requests != 1 {
				t.Fatal(*requests)
			}
		})
	}
}
