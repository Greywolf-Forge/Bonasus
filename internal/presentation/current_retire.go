// SPDX-License-Identifier: MIT
package presentation

import (
	"fmt"

	"bonasusx5/internal/nap"
)

func RetireCurrentRuntime(runtime nap.CurrentRuntime) error {
	switch owner := runtime.(type) {
	case *ParticleInstance:
		if owner == nil {
			return fmt.Errorf("nil CURRENT particle retirement owner")
		}
		*owner = ParticleInstance{issue: "CURRENT particle namespace retired"}
		return nil
	default:
		return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("CURRENT runtime %T has no physical retirement receiver", runtime)}
	}
}
