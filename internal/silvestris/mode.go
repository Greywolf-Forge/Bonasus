// SPDX-License-Identifier: MIT

package silvestris

import "os"

var renderer = os.Getenv("BONASUS_RENDERER")

func GPU() bool   { return renderer == "" || renderer == "silvestrisx2" || renderer == "gpu" }
func X2() bool    { return GPU() || renderer == "optimized" }
func Valid() bool { return X2() || renderer == "reference" }
