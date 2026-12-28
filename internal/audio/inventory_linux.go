// SPDX-License-Identifier: MIT
package audio

import "context"

func DeviceInventory(ctx context.Context, address string) (*Devices, error) {
	return PulseInventory(ctx, address)
}
