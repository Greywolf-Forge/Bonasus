package script

import (
	_ "embed"
	"strconv"
)

//go:embed stdlib/ConfigParser.py
var configParserSource string

//go:embed stdlib/xmllib.py
var xmlLibrarySource string

//go:embed stdlib/sets.py
var setsSource string

func stdlibBootstrap() string {
	return "\n_configparser_source = " + strconv.Quote(configParserSource) + ".encode('utf-8')\n" +
		"_sets_source = " + strconv.Quote(setsSource) + ".encode('utf-8')\n" +
		"_xmllib_source = " + strconv.Quote(xmlLibrarySource) + ".encode('utf-8')\n"
}
