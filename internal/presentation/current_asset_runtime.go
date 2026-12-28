// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/nap"

func CurrentAssetRuntimeResolver(process *ParticleProcess) nap.CurrentAssetRuntimeResolver {
	return CurrentParticleRuntimeResolver(process)
}
