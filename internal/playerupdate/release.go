// SPDX-License-Identifier: MIT

package playerupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"bonasusx5/internal/releasehttp"
)

const (
	repository = "Greywolf-Forge/Bonasus"
	catalog    = "https://api.github.com/repos/" + repository + "/releases"
	downloads  = "https://github.com/" + repository + "/releases/download/"
	maxArchive = 256 << 20
	maxPlayer  = 512 << 20
	maxNotes   = 2 << 20
)

var (
	ErrVersion   = errors.New("unrecognized Bonasus release version")
	ErrAssets    = errors.New("missing or incomplete Bonasus package")
	ErrIntegrity = errors.New("Bonasus verification failed")
	number       = regexp.MustCompile("^(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)(?:-(alpha|beta|rc)(?:[.]?(0|[1-9][0-9]*))?)?$")
)

type version [5]int

func parse(s string) (v version, ok bool) {
	match := number.FindStringSubmatch(s)
	if match == nil {
		return v, false
	}
	for i, part := range match[1:] {
		if i == 3 {
			switch part {
			case "alpha":
				v[i] = 1
			case "beta":
				v[i] = 2
			case "rc":
				v[i] = 3
			case "":
				v[i] = 4
			}
			continue
		}
		if i == 4 && part == "" {
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return v, false
		}
		v[i] = n
	}
	return v, true
}
func (v version) newer(than version) bool {
	for i, n := range v {
		if n != than[i] {
			return n > than[i]
		}
	}
	return false
}

type asset struct {
	Name, State, Digest string
	URL                 string `json:"browser_download_url"`
	Size                int64
}
type record struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Assets            []asset
}
type Release struct {
	Version       string
	Size          int64
	archive, sums asset
}

func (r record) candidate(system string) (*Release, error) {
	name := strings.TrimPrefix(r.Tag, "v")
	ext := ".tar.gz"
	switch system {
	case "linux":
	case "windows":
		ext = ".zip"
	default:
		return nil, ErrAssets
	}
	file := "Bonasus-" + name + "-" + system + "-x64" + ext
	result := &Release{Version: name}
	for _, a := range r.Assets {
		var dst *asset
		var limit int64
		switch a.Name {
		case file:
			dst, limit = &result.archive, maxArchive
		case "SHA256SUMS":
			dst, limit = &result.sums, 64<<10
		default:
			continue
		}
		digest, ok := strings.CutPrefix(a.Digest, "sha256:")
		decoded, err := hex.DecodeString(digest)
		if !ok || err != nil || len(decoded) != sha256.Size || a.Digest != strings.ToLower(a.Digest) ||
			dst.Name != "" || a.Size <= 0 || a.Size > limit || a.State != "uploaded" || a.URL != downloads+r.Tag+"/"+a.Name {
			return nil, ErrAssets
		}
		*dst = a
	}
	if result.archive.Size == 0 || result.sums.Size == 0 {
		return nil, ErrAssets
	}
	result.Size = result.archive.Size
	return result, nil
}

func Latest(ctx context.Context, current string) (*Release, error) {
	return lookup(ctx, current, runtime.GOOS)
}
func lookup(ctx context.Context, current, system string) (*Release, error) {
	base, ok := parse(strings.TrimPrefix(current, "v"))
	if !ok {
		return nil, ErrVersion
	}
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	var candidate record
	best := base
	for page := 1; ; page++ {
		if page > 10 {
			return nil, errors.New("too many GitHub release pages")
		}
		address := fmt.Sprintf("%s?per_page=100&page=%d", catalog, page)
		data, err := releasehttp.Read(ctx, address, 8<<20)
		if err != nil {
			return nil, err
		}
		var rows []record
		if json.Unmarshal(data, &rows) != nil || rows == nil || len(rows) > 100 {
			return nil, errors.New("invalid GitHub releases response")
		}
		for _, row := range rows {
			s, tag := strings.CutPrefix(row.Tag, "v")
			v, valid := parse(s)
			if row.Draft || !tag || !valid || !v.newer(best) {
				continue
			}
			if base[3] == 4 && (row.Prerelease || v[3] != 4) {
				continue
			}
			best, candidate = v, row
		}
		if len(rows) < 100 {
			break
		}
	}
	if candidate.Tag == "" {
		return nil, nil
	}
	return candidate.candidate(system)
}
