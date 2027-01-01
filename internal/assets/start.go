package assets

import "strings"

const DefaultStartEra = "ERA_ANCIENT"

type StartPreferences struct {
	Map, World, Climate, SeaLevel, Era, Speed, Handicap string
	OptionBits, VictoryBits                             string
	MapSeed, SyncSeed                                   uint32
}

func (c *Catalog) StartPreferences() StartPreferences { return c.menuDefaults }
func startPreferences(game, config map[string]string) StartPreferences {

	value := func(key, fallback string) string {
		if got, ok := game[key]; ok {
			return strings.TrimSpace(got)
		}
		return fallback
	}
	return StartPreferences{
		Map: value("map", "Fractal"), World: value("worldsize", "WORLDSIZE_STANDARD"),
		Climate: value("climate", "CLIMATE_TEMPERATE"), SeaLevel: value("sealevel", "SEALEVEL_MEDIUM"),
		Era: value("era", DefaultStartEra), Speed: value("gamespeed", "GAMESPEED_NORMAL"), Handicap: value("quickhandicap", "HANDICAP_CHIEFTAIN"),
		OptionBits: value("gameoptions", "EMPTY"), VictoryBits: value("victoryconditions", "EMPTY"),
		MapSeed: uint32(iniNumber(config, "maprandseed", 0)), SyncSeed: uint32(iniNumber(config, "syncrandseed", 0)),
	}
}
