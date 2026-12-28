// SPDX-License-Identifier: MIT

package corepackage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	indexURL    = "https://raw.githubusercontent.com/Greywolf-Forge/Bonasus-Gamecores/main/index.json"
	downloadURL = "https://github.com/Greywolf-Forge/Bonasus-Gamecores/releases/download/"
	maxIndex    = 1 << 20
	maxPackage  = 64 << 20
	adapterABI  = 1
)

var (
	profileID = regexp.MustCompile(`^[a-z][a-z0-9]{0,47}$`)
	releaseID = regexp.MustCompile(`^gc-[1-9][0-9]{0,8}$`)
)

type Build struct {
	ID, DLL, Image string
}

func digest(s string) bool {
	if len(s) != 2*sha256.Size || s != strings.ToLower(s) {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func (b Build) valid() bool {
	return profileID.MatchString(b.ID) && digest(b.DLL) && digest(b.Image)
}

type profile struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Version string   `json:"version"`
	SDK     string   `json:"sdk"`
	ABI     int      `json:"abi"`
	DLLs    []string `json:"original_dll_sha256"`
	Credits string   `json:"credits"`
	License string   `json:"license"`
}

type target struct {
	OS      string `json:"os"`
	Arch    string `json:"arch"`
	Release string `json:"release"`
	Image   string `json:"library_sha256"`
}

type manifest struct {
	profile
	target
}

type archive struct {
	target
	SHA       string `json:"sha256"`
	Size      int64  `json:"size"`
	Signature string `json:"signature,omitempty"`
}

type record struct {
	profile
	Packages []archive `json:"packages"`
}

type Index struct {
	profiles map[string]record
}

func decode(data []byte, out any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("unexpected data after JSON object")
	}
	return nil
}

func parseIndex(data []byte) (*Index, error) {
	var file struct {
		Schema   int      `json:"schema"`
		Profiles []record `json:"profiles"`
	}
	if err := decode(data, &file); err != nil || file.Schema != 1 || len(file.Profiles) == 0 {
		return nil, errors.New("invalid or unsupported GameCore index")
	}
	idx := &Index{profiles: make(map[string]record)}
	ids := make(map[string]bool)
	for _, p := range file.Profiles {
		if !profileID.MatchString(p.ID) || ids[p.ID] || p.ABI <= 0 || len(p.DLLs) == 0 || p.Packages == nil ||
			strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Version) == "" || strings.TrimSpace(p.SDK) == "" ||
			strings.TrimSpace(p.Credits) == "" || strings.TrimSpace(p.License) == "" {
			return nil, errors.New("invalid or duplicate GameCore profile")
		}
		ids[p.ID] = true
		for _, dll := range p.DLLs {
			if _, found := idx.profiles[dll]; !digest(dll) || found {
				return nil, errors.New("invalid or duplicate GameCore DLL digest")
			}
			idx.profiles[dll] = p
		}
		seen := make(map[[3]string]bool)
		for _, a := range p.Packages {
			version := [3]string{a.OS, a.Arch, a.Release}
			if a.OS == "" || a.Arch == "" || !releaseID.MatchString(a.Release) ||
				!digest(a.Image) || !digest(a.SHA) || a.Size <= 0 || a.Size > maxPackage || seen[version] {
				return nil, errors.New("invalid or duplicate GameCore package")
			}
			seen[version] = true
		}
	}
	return idx, nil
}

func (i *Index) find(b Build) (manifest, archive, bool) {
	return i.findApproved(b, b.Image)
}

func (i *Index) findApproved(b Build, image string) (manifest, archive, bool) {
	p, ok := i.profiles[b.DLL]
	if !ok || p.ID != b.ID || p.ABI != adapterABI {
		return manifest{}, archive{}, false
	}
	var best archive
	var latest int
	for _, a := range p.Packages {
		if a.Image != image || !a.approved(b, releaseKey) {
			continue
		}
		n, _ := strconv.Atoi(strings.TrimPrefix(a.Release, "gc-"))
		if n > latest {
			latest, best = n, a
		}
	}
	return manifest{p.profile, best.target}, best, latest != 0
}

func (i *Index) Available(b Build) bool {
	_, _, ok := i.find(b)
	return ok
}

func redirect(req *http.Request, via []*http.Request) error {
	if len(via) < 5 && req.URL.Scheme == "https" && req.URL.User == nil {
		switch req.URL.Host {
		case "github.com", "raw.githubusercontent.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
			return nil
		}
	}
	return errors.New("unexpected GameCore download redirect")
}

func get(ctx context.Context, address string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Bonasus-GameCore/1")
	client := http.Client{CheckRedirect: redirect}
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		return nil, errors.New("could not connect to GitHub")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub HTTP %d", res.StatusCode)
	}
	if res.ContentLength > limit {
		return nil, errors.New("GameCore response too large")
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("GameCore response too large")
	}
	return b, nil
}

func Fetch(ctx context.Context) (*Index, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	b, err := get(ctx, indexURL, maxIndex)
	if err != nil {
		return nil, err
	}
	return parseIndex(b)
}
