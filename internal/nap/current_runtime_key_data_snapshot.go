// SPDX-License-Identifier: MIT
package nap

type CurrentRuntimeKeyDataSnapshot interface {
	SnapshotCurrentKeyData(CurrentRuntime, *CurrentKeyDataSnapshot) error
}
