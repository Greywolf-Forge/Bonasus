// SPDX-License-Identifier: MIT

package releasehttp

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"bonasusx5/internal/hostenv"
)

type unexpectedTransport struct{ t *testing.T }

func (u unexpectedTransport) RoundTrip(*http.Request) (*http.Response, error) {
	u.t.Error("offline request reached the transport")
	return nil, errors.New("unexpected request")
}

func TestOfflineStopsBeforeTransport(t *testing.T) {
	t.Setenv(hostenv.OfflineKey, "1")
	transport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = transport })
	http.DefaultTransport = unexpectedTransport{t}
	for _, host := range []string{"github.com", "api.github.com", "raw.githubusercontent.com", "release-assets.githubusercontent.com"} {
		if _, err := Read(t.Context(), "https://"+host+"/", 128); err == nil || !strings.Contains(err.Error(), "--offline") {
			t.Errorf("%s returned %v", host, err)
		}
	}
}
