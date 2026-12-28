//go:build (!linux && !windows) || !amd64 || !cgo || !bts319

package gamecore

import "io"

func TransferRandom(path string, input io.Reader, output io.Writer) (Observation, error) {
	return Observation{}, ErrUnavailable
}

func WithCoreDataProvider(path string, use func(Provider) error) (ProviderEvidence, error) {
	return ProviderEvidence{}, ErrUnavailable
}

func RulesDataProvider(rules string) (ProviderOpener, error) {
	return nil, ErrUnavailable
}

func WithProvider(path string, use func(Provider) error) (ProviderEvidence, error) {
	return ProviderEvidence{}, ErrUnavailable
}
