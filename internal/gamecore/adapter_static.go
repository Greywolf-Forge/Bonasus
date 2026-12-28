//go:build bts319 && !x5modules && (linux || windows) && amd64 && cgo

package gamecore

import "fmt"

func checkAdapter(pair rulesPair) error {
	if pair.adapter != "bts319" {
		return fmt.Errorf("unavailable SDK adapter %q", pair.adapter)
	}
	return nil
}

func bindAdapter(pair rulesPair) error { return checkAdapter(pair) }

func BindProfileAdapter(rules string) error { return checkAdapter(identifyRules(rules)) }
func ProfileAdapterReady() bool             { return true }
