//go:build bts319 && x5modules && (linux || (windows && and1091)) && amd64 && cgo

package gamecore

func init() {
	var pair *rulesPair
	for i := range ports {
		if ports[i].retail == andRetailSHA {
			pair = &ports[i]
		}
	}
	if pair == nil {
		panic("missing campaign ABI profile")
	}
	pair.operations |= campaignOperation
	pair.requiredBindings = ""

	pair.actions = [4]ActionEnumPrefix{
		{72, "c271bfe3031c50d7d31cd83c8a2a6208c7710837a115234e9fc8032dca2b6ae5"},
		{64, "a001e2ec3be1f4ccf592aaf5d94ba1907aaf657efd967c1716e10cbd22731f78"},
		{17, "c28c62e80a8514d7820d7c866abe1432724a69858c925868ff2b4c2430b81345"},
		{30, "f6b18b542ddb486c995a025df873c39831fea0e1d7f0b9c158220018b25bc625"},
	}
}
