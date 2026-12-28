//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"
	"fmt"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc"
)

type applicationFonts struct {
	game, small, number *gfc.FFontProvider
	firstSymbol         int32
	unreturned          *gfc.FFontProvider
	awaitingInput       *gfc.FFontProvider
	initFailure         error
	initialized         bool
	closing, closed     bool
	closePhase          uint8
	closeFailure        error
}

type applicationFontSource struct {
	host     *services
	provider gamecore.Provider
}

var _ gfc.FFontProviderSource = applicationFontSource{}
var _ gfc.FFontSymbolApplication = applicationFontSource{}

func (s applicationFontSource) check() error {
	if err := Check(s.provider); err != nil {
		return err
	}
	if activeClient.Load().host != s.host {
		return errors.New("FFont source belongs to another application")
	}
	return nil
}

func BindApplicationFFontRendererSource(p gamecore.Provider, source gfc.FFontRendererSource) error {
	if err := Check(p); err != nil {
		return err
	}
	if source == nil {
		return errors.New("application FFont renderer source is missing")
	}
	h := activeClient.Load().host
	if h.done || h.font.application != nil || h.font.rendererSource != nil {
		return errors.New("application FFont renderer source bound after font entry or bound twice")
	}
	h.font.rendererSource = source
	return nil
}

func (s applicationFontSource) CurrentFFontRenderer() (gfc.FFontOnscreenColorBufferSource, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	source := s.host.font.rendererSource
	if source == nil {
		return nil, errors.New("application FFont renderer source is not bound")
	}
	return source.CurrentFFontRenderer()
}

func (s applicationFontSource) MaxNumSymbols() (int32, error) {
	if err := s.check(); err != nil {
		return 0, err
	}
	return MaxFontSymbols(s.provider)
}

func (s applicationFontSource) FirstFontSymbol() (int32, error) {
	if err := s.check(); err != nil {
		return 0, err
	}
	if s.host.font.application == nil {
		return -1, nil
	}
	return s.host.font.application.firstSymbol, nil
}

func (s applicationFontSource) AssignFontIDs(first, padding int32) error {
	if err := s.check(); err != nil {
		return err
	}
	return s.host.assignFontIDs(s.provider, first, padding)
}

func (s applicationFontSource) FontGroups() ([]gametext.FontGroup, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	return readFontGroups(s.provider)
}

func (s applicationFontSource) FontArtPath(tag string) (string, error) {
	if err := s.check(); err != nil {
		return "", err
	}
	return InterfaceGraphic(s.provider, tag)
}

func (s applicationFontSource) GameFontProvider() (*gfc.FFontProvider, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	if s.host.font.application == nil {
		return nil, nil
	}
	return s.host.font.application.game, nil
}

func (h *services) initApplicationFonts(p gamecore.Provider) (err error) {
	source := applicationFontSource{h, p}
	if err := source.check(); err != nil {
		return err
	}
	if h.font.application != nil {
		return errors.Join(errors.New("application font initialization already reached"), h.font.application.initFailure)
	}
	if h.graphicsAssets == nil {
		return errors.New("application fonts require the existing graphics assets owner")
	}
	fonts := &applicationFonts{firstSymbol: -1}
	h.font.application = fonts
	defer func() {
		if err != nil {
			fonts.initFailure = err
		}
	}()

	large, err := h.captionBitmapBank(p, "FONTS_GAMEFONT")
	if err != nil {
		return err
	}
	fonts.firstSymbol = int32(large.Font.SymbolStart)
	if _, err := h.captionBitmapBank(p, "FONTS_SMALLFONT"); err != nil {
		return err
	}

	for _, step := range []struct {
		slot      **gfc.FFontProvider
		tag       string
		inputCell gfc.FFontCharacterIdentity
	}{
		{&fonts.game, "FONTS_GAMEFONT", gfc.FFontDefaultCharacters},
		{&fonts.small, "FONTS_SMALLFONT", gfc.FFontDefaultCharacters},
		{&fonts.number, "FONTS_NUMBERFONT", gfc.FFontNumberCharacters},
	} {
		outer, e := gfc.AllocateFFontProvider(source)
		if e != nil {
			fonts.unreturned = outer
			return fmt.Errorf("%s outer: %w", step.tag, e)
		}

		fonts.awaitingInput = outer
		input, e := gfc.BorrowFFontCharacterInput(h.graphicsAssets, step.inputCell)
		if e != nil {
			return fmt.Errorf("%s character input: %w", step.tag, e)
		}
		*step.slot = outer
		fonts.awaitingInput = nil
		if e := outer.Initialize(h.graphicsAssets, source, input, step.tag); e != nil {
			return fmt.Errorf("%s Initialize: %w", step.tag, e)
		}
	}
	fonts.initialized = true
	return nil
}

func (h *services) borrowGameFont(p gamecore.Provider) (*gfc.FFont, error) {
	source := applicationFontSource{h, p}
	if err := source.check(); err != nil {
		return nil, err
	}
	fonts := h.font.application
	if h.done || fonts == nil || fonts.closing || fonts.closed {
		return nil, errors.New("GameFont borrow outside the live application")
	}
	outer, err := source.GameFontProvider()
	if err != nil {
		return nil, err
	}
	if outer == nil {
		return nil, errors.New("GameFont outer slot is NULL")
	}
	return outer.BorrowResource()
}

func (h *services) closeApplicationFonts() error {
	fonts := h.font.application
	if fonts == nil || fonts.closed {
		return nil
	}
	if fonts.closeFailure != nil {
		return fonts.closeFailure
	}
	fonts.closing = true
	if fonts.unreturned != nil {
		fonts.closeFailure = errors.Join(errors.New("application font outer constructor did not return; normal unwind is unavailable"), fonts.initFailure)
		return fonts.closeFailure
	}
	if fonts.awaitingInput != nil {
		fonts.closeFailure = errors.Join(errors.New("application font outer awaits its character input before publication; normal unwind is unavailable"), fonts.initFailure)
		return fonts.closeFailure
	}
	slots := []**gfc.FFontProvider{&fonts.game, &fonts.small, &fonts.number}
	for int(fonts.closePhase) < len(slots) {
		slot := slots[fonts.closePhase]
		if *slot != nil {
			if err := (*slot).Destroy(); err != nil {
				fonts.closeFailure = errors.Join(err, fonts.initFailure)
				return fonts.closeFailure
			}
		}
		*slot = nil
		fonts.closePhase++
	}
	fonts.closed = true
	return nil
}
