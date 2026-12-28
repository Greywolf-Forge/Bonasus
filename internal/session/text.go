//go:build bts319 && linux && amd64 && cgo

package session

/*
#include <stdlib.h>
#include "text.h"
*/
import "C"
import (
	"errors"
	"fmt"
	"math"
	"runtime/cgo"
	"strconv"

	"unsafe"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/xmlhost"
)

type textService struct {
	font           fontState
	alphabet       gametext.Alphabet
	alphabetLoaded bool
	language       int32
	messagesText   *gametext.Catalog
	translations   *gametext.Catalog
}

//export x5_text_language
func x5_text_language(token C.uintptr_t) C.int32_t {
	host := cgo.Handle(token).Value().(*services)
	return C.int32_t(host.language)
}

func wideText(data *C.x5_wide, count C.size_t) (string, error) {
	if data == nil || uint64(count) > uint64(math.MaxInt/4) {
		return "", errors.New("invalid SDK wide text span")
	}
	src, err := sdkRunes(unsafe.Pointer(data), int(count))
	return string(src), err
}

//export x5_text_add
func x5_text_add(token C.uintptr_t, key *C.char, value *C.x5_wide, n C.size_t, gender *C.x5_wide, ng C.size_t, plural *C.x5_wide, np C.size_t) C.int {
	host := cgo.Handle(token).Value().(*services)
	if host.err != nil {
		return 0
	}
	if host.messagesText == nil || len(host.sources) == 0 || key == nil {
		host.fail(errors.New("SDK addText outside active text file"))
		return 0
	}
	body, e := wideText(value, n)
	if e != nil {
		host.fail(e)
		return 0
	}
	g, e := wideText(gender, ng)
	if e != nil {
		host.fail(e)
		return 0
	}
	p, e := wideText(plural, np)
	if e != nil {
		host.fail(e)
		return 0
	}
	decoded, e := host.codePage.Decode([]byte(C.GoString(key)))
	if e != nil {
		host.fail(e)
		return 0
	}
	if e = host.messagesText.Add(decoded, gametext.Entry{Value: body, Gender: g, Plural: p, Source: host.sources[len(host.sources)-1]}); e != nil {
		host.fail(e)
		return 0
	}
	return 1
}

func (h *services) installationAlphabet() (gametext.Alphabet, error) {
	if !h.alphabetLoaded {
		letters, err := gametext.InstallationAlphabet(h.catalog)
		if err != nil {
			return nil, err
		}
		h.alphabet = letters
		h.alphabetLoaded = true
	}
	return h.alphabet, nil
}

func loadText(p gamecore.Provider, host *services) (*gametext.Catalog, error) {
	stage := host.translations
	if stage == nil {
		stage = &gametext.Catalog{}
	} else {
		stage.ClearTranslations()
	}
	host.messagesText = stage
	defer func() { host.messagesText = nil }()
	var fail C.x5_failure
	ok := C.x5_game_text_v1(p.Handle, p.Base, C.int32_t(host.language), &fail)
	if host.err != nil {
		return nil, host.err
	}
	if ok == 0 {
		return nil, errors.New(C.GoString(&fail.text[0]))
	}
	if len(host.open) != 0 || stage.Entries() == 0 {
		return nil, fmt.Errorf("invalid SDK text load: %d open cursors, %d entries", len(host.open), stage.Entries())
	}
	alphabet, err := host.installationAlphabet()
	if err != nil {
		return nil, err
	}
	stage.ActivateLanguage(host.language, alphabet)
	host.translations = stage
	return stage, nil
}

func ApplicationText(p gamecore.Provider, key string, args ...gametext.Argument) (string, error) {
	if err := Check(p); err != nil {
		return "", err
	}
	catalog := activeClient.Load().host.translations
	if catalog == nil {
		catalog = &gametext.Catalog{}
	}
	return catalog.PythonText(key, args)
}

func ApplicationObjectText(p gamecore.Provider, key string, raw bool, form int32) (string, error) {
	if err := Check(p); err != nil {
		return "", err
	}
	h := activeClient.Load().host
	if raw {
		var err error
		if key, err = h.codePage.Decode([]byte(key)); err != nil {
			return "", err
		}
	}
	catalog := h.translations
	if catalog == nil {
		catalog = &gametext.Catalog{}
	}
	return catalog.Object(key, uint32(form), false)
}

func ApplicationSymbol(p gamecore.Provider, key string) (string, error) {
	if e := Check(p); e != nil {
		return "", e
	}
	c := activeClient.Load().host.translations
	if c == nil {
		return "", errors.New("active SDK translator symbols have not been initialized")
	}
	return c.Symbol(key)
}

type TextResult struct {
	Globals            Result
	Entries, Additions int
	Sources            []assets.Source
}

func WithTexts(path string, catalog *assets.Catalog, language int32, use func(gamecore.Provider, *gametext.Catalog) error) (result TextResult, err error) {
	return withTexts(path, catalog, language, xmlhost.CommonACP, gamecore.WithProvider, use)
}

func ReadTextCatalog(path string, catalog *assets.Catalog, language int32, cp xmlhost.CodePage) (*gametext.Catalog, TextResult, error) {
	var texts *gametext.Catalog
	result, err := withTexts(path, catalog, language, cp, gamecore.WithCoreDataProvider, func(_ gamecore.Provider, loaded *gametext.Catalog) error {
		texts = loaded
		return nil
	})
	if err != nil {
		return nil, result, err
	}
	return texts, result, nil
}

func withTexts(path string, catalog *assets.Catalog, language int32, cp xmlhost.CodePage, open openGlobalsProvider, use func(gamecore.Provider, *gametext.Catalog) error) (result TextResult, err error) {
	if catalog == nil || language < 0 || use == nil {
		return result, errors.New("missing localization catalog, language, or client")
	}
	host := &services{xmlService: xmlService{catalog: catalog, codePage: cp}, textService: textService{language: language}}
	result.Globals, err = runGlobals(path, host, open, func(p gamecore.Provider) error {
		if err := loadDefines(p, host); err != nil {
			return err
		}
		start := len(host.sources)
		text, err := loadText(p, host)
		result.Sources = append([]assets.Source(nil), host.sources[start:]...)
		if err != nil {
			return err
		}
		result.Entries, result.Additions = text.Entries(), text.Additions()
		return use(p, text)
	})
	return
}

//export x5_text_set_language
func x5_text_set_language(token C.uintptr_t, next C.int32_t) {
	h := cgo.Handle(token).Value().(*services)
	current := activeClient.Load()
	if current == nil || current.host != h || current.token != uintptr(token) {
		h.fail(errors.New("language setter outside active application"))
		return
	}
	if err := h.setLanguage(current.provider, int32(next)); err != nil {
		h.fail(err)
	}
}

func (h *services) setLanguage(p gamecore.Provider, next int32) error {
	if err := Check(p); err != nil {
		return err
	}
	if next == h.language {
		return nil
	}
	if h.messagesText != nil || len(h.open) != 0 {
		return errors.New("language change during XML load")
	}
	var count C.int32_t
	var f C.x5_failure
	if C.x5_text_language_count_v1(p.Handle, p.Base, &count, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}

	if next >= int32(count) {
		return nil
	}
	if e := h.applicationINI.SetPreference("CONFIG", "Language", strconv.Itoa(int(next)), "Language"); e != nil {
		return e
	}
	h.language = next
	if h.translations == nil {
		return nil
	}
	if _, e := loadText(p, h); e != nil {
		return e
	}
	if C.x5_text_infos_reset_v1(p.Handle, p.Base, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}

	if h.hud.log != nil {
		h.hud.log.resetPresentation()
	}
	return Check(p)
}

func ApplicationLanguage(p gamecore.Provider) (int32, error) {
	if e := Check(p); e != nil {
		return 0, e
	}
	return activeClient.Load().host.language, nil
}
