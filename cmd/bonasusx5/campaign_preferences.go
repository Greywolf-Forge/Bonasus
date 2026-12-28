// SPDX-License-Identifier: MIT
package main

import (
	"flag"
	"fmt"
	"strconv"

	"bonasusx5/internal/assets"
)

type campaignSource struct {
	*assets.Catalog
	fullscreen bool
}

type campaignNumber struct {
	option, key, description string
	read                     func(campaignSource) int32
}

func campaignFlag(on bool) int32 {
	if on {
		return 1
	}
	return 0
}

var campaignNumbers = [...]campaignNumber{
	{"initial-autosave-interval", "AutoSaveInterval", "Turns between automatic saves", func(c campaignSource) int32 {
		interval, _ := c.AutoSaveSettings()
		return interval
	}},
	{"initial-max-autosaves", "MaxAutoSaves", "Number of automatic saves to keep", func(c campaignSource) int32 {
		_, maximum := c.AutoSaveSettings()
		return maximum
	}},
	{"initial-language", "Language", "SDK language ordinal", func(c campaignSource) int32 { return c.Language() }},
	{"initial-fullscreen", "FullScreen", "Start in fullscreen mode", func(c campaignSource) int32 { return campaignFlag(c.fullscreen) }},
	{"initial-mouse-scrolling", "MouseScrolling", "Scroll at window edges", func(c campaignSource) int32 { return campaignFlag(c.WindowMouseScrolling()) }},
	{"initial-field-of-view", "FIELD_OF_VIEW", "Camera field of view", func(c campaignSource) int32 { return c.CameraFieldOfView() }},
	{"initial-cut-trees", "CutTrees", "Enable tree region cutting", func(c campaignSource) int32 { return campaignFlag(c.CutTrees()) }},
	{"initial-minimap-filter", "MinimapTrilinearFilter", "Minimap filtering", func(c campaignSource) int32 { return campaignFlag(c.MinimapLinear()) }},
	{"initial-unit-paging", "DynamicUnitPaging", "Dynamic unit paging", func(c campaignSource) int32 { return campaignFlag(c.DynamicUnitPaging()) }},
	{"initial-no-tech-splash", "NoTechSplash", "Skip technology splash", func(c campaignSource) int32 { return campaignFlag(c.NoTechSplash()) }},
	{"initial-no-intro", "NoIntroMovie", "Skip intro movie", func(c campaignSource) int32 { return campaignFlag(c.NoIntroMovie()) }},
	{"initial-hide-movie-background", "HideMovieBackground", "Hide movie background", func(c campaignSource) int32 { return campaignFlag(c.HideMovieBackground()) }},
	{"initial-end-slides", "EndSlides", "End slide shows automatically", func(c campaignSource) int32 { end, _ := c.SlideshowOptions(); return campaignFlag(end) }},
	{"initial-pop-slides", "PopSlides", "Quick slide show transitions", func(c campaignSource) int32 { _, pop := c.SlideshowOptions(); return campaignFlag(pop) }},
	{"initial-hide-python-exceptions", "HidePythonExceptions", "Use the selected script error dialog policy", func(c campaignSource) int32 { return campaignFlag(!c.ScriptErrorPopups()) }},
}

func appendCampaignPreferences(args []string, catalog *assets.Catalog, fullscreen bool) []string {
	source := campaignSource{catalog, fullscreen}
	for _, setting := range campaignNumbers {
		args = append(args, fmt.Sprintf("--%s=%d", setting.option, setting.read(source)))
	}
	return args
}

func bindCampaignPreferences(flags *flag.FlagSet) {
	for _, setting := range campaignNumbers {
		flags.String(setting.option, "", setting.description+" in a new private profile")
	}
}

type campaignDefault struct {
	key   string
	value int32
}

func campaignDefaults(flags *flag.FlagSet) ([]campaignDefault, error) {
	var values []campaignDefault
	for _, setting := range campaignNumbers {
		if !flagSetExplicitly(flags, setting.option) {
			continue
		}
		n, err := strconv.ParseInt(flags.Lookup(setting.option).Value.String(), 10, 32)
		if err != nil {
			return nil, fmt.Errorf("invalid %s: %w", setting.key, err)
		}
		values = append(values, campaignDefault{setting.key, int32(n)})
	}
	return values, nil
}
