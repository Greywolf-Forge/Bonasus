package gametext

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/sfnt"
)

var installationLetters = map[string]string{
	"Polski": "ĄĆĘŁŃŚŹŻąćęłńśźż",
}

type Alphabet map[rune]rune

func InstallationAlphabet(a *assets.Catalog) (Alphabet, error) {
	f, src, err := a.OpenThemeResource("Resource", "Fonts/Sylfaenciv4.ttf")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(f)
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	if int64(len(data)) != src.Size {
		return nil, io.ErrUnexpectedEOF
	}
	var letters strings.Builder
	for _, s := range installationLetters {
		letters.WriteString(s)
	}
	aliases, err := sfnt.LatinAliases(data, letters.String())
	if err != nil {
		return nil, fmt.Errorf("%s: %w", src.Path, err)
	}
	return aliases, nil
}

func (c *Catalog) ActivateLanguage(language int32, alphabet Alphabet) {
	label, _ := c.Lookup(fmt.Sprintf("TXT_KEY_LANGUAGE_%d", language))
	name := strings.TrimSpace(label.Value)
	defer c.bindInterface(name)
	letters := installationLetters[name]
	if len(alphabet) == 0 || label.Source.Overlay || letters == "" {
		return
	}
	decode := func(r rune) rune {
		if r <= 255 {
			if target, ok := alphabet[r]; ok && strings.ContainsRune(letters, target) {
				return target
			}
		}
		return r
	}
	for key, e := range c.entries {
		if e.Source.Overlay {
			continue
		}
		if decoded := strings.Map(decode, e.Value); decoded != e.Value {
			e.Value = decoded
			c.entries[key] = e
			delete(c.rawTemplates, key)
		}
	}
}
