// SPDX-License-Identifier: MIT

package releasehttp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"bonasusx5/internal/hostenv"
)

func Redirect(req *http.Request, via []*http.Request) error {
	if len(via) < 5 && req.URL.Scheme == "https" && req.URL.User == nil {
		switch req.URL.Host {
		case "github.com", "raw.githubusercontent.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
			return nil
		}
	}
	return errors.New("unexpected GitHub download redirect")
}

func Download(ctx context.Context, address string, limit int64, dst io.Writer) error {
	if hostenv.Offline() {
		return errors.New("downloads disabled by --offline")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	client := http.Client{CheckRedirect: Redirect}
	req.Header.Set("User-Agent", "Bonasus/1")
	if req.URL.Host == "api.github.com" {
		if req.URL.Scheme != "https" || req.URL.User != nil {
			return errors.New("invalid GitHub API address")
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	} else if err = Redirect(req, nil); err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		return errors.New("could not connect to GitHub")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub HTTP %d", res.StatusCode)
	}
	if res.ContentLength > limit {
		return errors.New("GitHub response too large")
	}
	n, err := io.Copy(dst, io.LimitReader(res.Body, limit+1))
	if err != nil {
		return err
	}
	if n > limit {
		return errors.New("GitHub response too large")
	}
	return ctx.Err()
}
func Read(ctx context.Context, address string, limit int64) ([]byte, error) {
	var b bytes.Buffer
	if err := Download(ctx, address, limit, &b); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
