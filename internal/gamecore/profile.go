package gamecore

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/save"
)

const roadToWarSHA = "b40ad9d1d830c0a05b88500ac64d3c16059696dfa3f9461be7c2702dd8d91283"

type ActionEnumPrefix struct {
	Count  int
	Digest string
}

type actionLayout struct {
	extensions map[string][]string
}

type operation uint8

const (
	streamOperation operation = 1 << iota
	dataOperation
	applicationOperation
	taggedSetupOperation
	campaignOperation
)

type rulesPair struct {
	retail, image                      string
	operations                         operation
	adapter                            string
	btsScenario                        string
	family                             string
	localLinux, localWindows           string
	civSlots                           int
	initMapFlagSince, initLastVersion  uint32
	initModuleNames, initBeforeActions bool
	checksSavedAssets                  bool
	scripts                            *scriptPort

	actions                               [4]ActionEnumPrefix
	actionLayout                          *actionLayout
	storage                               SavedInfoStorage
	plotBattle, controlFlags, bombardData bool
	requiredBindings                      string
}

var builtins = []rulesPair{
	{retail: StockRetailSHA, image: StockSHA, adapter: "bts319", operations: streamOperation | dataOperation | applicationOperation,
		actions: [4]ActionEnumPrefix{
			{47, "85323711f44404513da0d4809d7c89bf31d6842819eb88b6c7b8923714bb8ebc"},
			{63, "0711a13e8ebe29c87b21b1f96f2c4bb0d904ac3a14743411823dbe400dade6c0"},
			{14, "a9f09c47e4227994166304bbe01451503357b57bed05c4a4e44cbc2674b105b9"},
			{19, "824906c22754e9274196dc6e6bc878932f2c5d0076da2af30a2ce5bd46226c4f"},
		}},
	{retail: roadToWarRetailSHA, image: roadToWarSHA, adapter: "bts319", operations: streamOperation | dataOperation,
		storage:    SavedInfoStorage{LeaderTraits: 712, CivilizationBuildings: 520, CivilizationUnits: 528},
		plotBattle: true, controlFlags: true, bombardData: true,
		actions: [4]ActionEnumPrefix{
			{55, "9bfb3cf33bd53445e14d058f899617afc437cb931dbfb64e8ae9d630011958ed"},
			{63, "0711a13e8ebe29c87b21b1f96f2c4bb0d904ac3a14743411823dbe400dade6c0"},
			{14, "a9f09c47e4227994166304bbe01451503357b57bed05c4a4e44cbc2674b105b9"},
			{27, "a876a5a932cc8e45d7c3f5a962ee487a14f6f7550d8d426a508f43c43eb5aa54"},
		}},

	{retail: andRetailSHA, adapter: "and1091",
		image:      "e2172573c2bca51145f1428702389b086199e4e45f48b143c63d4a51be08b7a8",
		scripts:    &revolutionPort,
		operations: taggedSetupOperation, requiredBindings: "interactive platform, XML indices and tagged restore"},
}

func identifyRules(rules string) rulesPair {

	if rules == "" || rules == StockSteamSHA {
		rules = StockRetailSHA
	}
	var match rulesPair
	for _, port := range ports {
		if port.retail != rules {
			continue
		}
		if port.operations&campaignOperation != 0 {
			return port
		}
		match = port
	}
	return match
}

func (p Provider) profile() rulesPair {
	image := p.ImageSHA256
	if p.contract != "" {
		image = p.contract
	}
	for _, port := range ports {
		if MatchesImage(port.image, image) {
			return port
		}
	}
	return rulesPair{}
}

func qualifiedImages(op operation) []string {
	var images []string
	for _, port := range ports {
		if port.operations&op != 0 {
			images = append(images, port.image)
		}
	}
	return images
}

type SavedInfoStorage struct {
	LeaderTraits, CivilizationBuildings, CivilizationUnits uintptr
}

func (p Provider) SavedInfoStorage() (SavedInfoStorage, bool) {
	storage := p.profile().storage
	return storage, storage != (SavedInfoStorage{})
}

func (p Provider) SavesPlotBattleState() bool { return p.profile().plotBattle }

func (p Provider) HasCityGraphics() bool {
	return p.identity != nil && p.profile().operations&(applicationOperation|campaignOperation) != 0
}

func (p Provider) InitBeforeActions() bool { return p.profile().initBeforeActions }

func (p Provider) InitLayout() save.InitLayout {
	r := p.profile()
	return save.InitLayout{MapFlagSince: r.initMapFlagSince, LastVersion: r.initLastVersion, ModuleNames: r.initModuleNames}
}

func (p Provider) UsesTaggedSetup() bool { return p.profile().operations&taggedSetupOperation != 0 }

func (p Provider) ChecksSavedAssets() bool { return p.profile().checksSavedAssets }

func IsolatedCampaign(rules string) bool {
	return identifyRules(rules).operations&campaignOperation != 0
}

func (p Provider) SavedPlayerExtensions() (controlFlags, bombardData bool) {
	port := p.profile()
	return port.controlFlags, port.bombardData
}

func (p Provider) ActionEnumPrefixes() ([4]ActionEnumPrefix, bool) {
	port := p.profile()
	return port.actions, port.operations&(dataOperation|campaignOperation) != 0
}

func (p Provider) ActionExtensions() map[string][]string {
	layout := p.profile().actionLayout
	if layout == nil {
		return nil
	}
	result := make(map[string][]string, len(layout.extensions))
	for key, names := range layout.extensions {
		result[key] = append([]string(nil), names...)
	}
	return result
}

const StockRetailSHA = "7f9f23905177396972f87a168ec785f006be1d5b9ff730484b05c565a9396278"

const StockSteamSHA = "9837629e59f23bfcb634fdf3908af0838fa53cd2595b0da99ef3a668efc96269"

const andRetailSHA = "a5a88ede5b0183cc5617c0f672fa74bfb62e7b8d76c7d5b856fed3647759e129"
const roadToWarRetailSHA = "3162ec50e18038ef25fa87f3272757dc4afc351e37cf0b5eb0344e5a7408e734"

var ErrUnavailable = errors.New("the BTS 3.19 Linux/amd64 SDK profile requires a cgo build with tools/x5-sdk")

type Mapping struct {
	Path                            string
	DeviceMajor, DeviceMinor, Inode uint64
}

type Provider struct {
	ImageSHA256  string
	contract     string
	Handle, Base unsafe.Pointer
	core         unsafe.Pointer
	identity     *byte
}

type ProviderOpener func(string, func(Provider) error) (ProviderEvidence, error)

type TerminalState uint8

const (
	TerminalUnknown TerminalState = iota
	TerminalNotStarted
	TerminalComplete
)

type ProviderEvidence struct {
	Provider                  Mapping
	SHA256Before, SHA256After string
	Terminal                  TerminalState
}

type FPU struct {
	HostCW, SDKCW, CallbackCW, RestoredCW   uint16
	HostMXCSR, CallbackMXCSR, RestoredMXCSR uint32
}

type Observation struct {
	ProviderEvidence
	Seed                  uint32
	ReadCalls, WriteCalls uint64
	FPU                   FPU
}

func TaggedSetupImage(rules string) (string, bool) {
	port := identifyRules(rules)
	return port.image, port.operations&taggedSetupOperation != 0
}
