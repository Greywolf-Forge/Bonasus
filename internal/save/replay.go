//go:build linux || windows

package save

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const replaySuffix = ".CivBeyondSwordReplay"

func PublishReplay(directory, player, date string, emit func(io.Writer) error) (string, error) {
	if directory == "" || emit == nil {
		return "", errors.New("replay output requires its directory and SDK producer")
	}

	stem := player + "_" + date
	if strings.ContainsAny(stem, "/\\\x00\r\n") || strings.ContainsFunc(stem, func(r rune) bool { return r > 127 }) {
		return "", fmt.Errorf("replay filename %q requires an unsupported path character or CRT locale", stem)
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return "", err
	}
	defer root.Close()
	nextName := func() (string, error) {
		list, e := root.Open(".")
		if e != nil {
			return "", e
		}
		defer list.Close()
		items, e := list.ReadDir(-1)
		if e != nil {
			return "", e
		}
		count := 0
		for _, item := range items {
			if !item.IsDir() && strings.HasSuffix(strings.ToLower(item.Name()), strings.ToLower(replaySuffix)) {
				count++
			}
		}
		next := fmt.Sprintf("%s_%d%s", stem, count, replaySuffix)
		for _, entry := range items {
			if strings.EqualFold(entry.Name(), next) {
				return "", fmt.Errorf("replay archive count selects existing file %q", next)
			}
		}
		return next, nil
	}
	name, err := nextName()
	if err != nil {
		return "", err
	}
	err = stageAt(root, "", emit, func(temporary string) error {
		for {
			link := root.Link(temporary, name)
			if !errors.Is(link, fs.ErrExist) {
				return link
			}
			current, e := nextName()
			if e != nil {
				return e
			}
			if current == name {
				return fmt.Errorf("replay archive count selects existing file %q", name)
			}
			name = current
		}
	})
	if err != nil {
		return "", err
	}
	return filepath.Join(directory, name), nil
}
