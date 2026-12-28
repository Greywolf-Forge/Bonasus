//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"fmt"
	"os"
	"sync"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentationdiag"
)

func refusedControllerReport(journal *presentationdiag.Journal) func(nap.RefusedController, error) {
	if journal == nil || journal.Policy() != presentationdiag.Degrade {
		return nil
	}
	var mu sync.Mutex
	seen := make(map[nap.RefusedController]struct{})
	return func(refused nap.RefusedController, cause error) {
		mu.Lock()
		_, known := seen[refused]
		seen[refused] = struct{}{}
		mu.Unlock()
		if known {
			return
		}
		fmt.Fprintf(os.Stderr, "Controller %d (%s) of %s has stopped: %v\n", refused.Record, refused.Type, refused.Source, cause)
		err := journal.Observe(presentationdiag.Event{
			Family: "model_controller", Operation: "UPDATE", Source: refused.Source,
			ObjectKnown: refused.Record >= 0, Object: uint32(refused.Record), Controller: refused.Type,
			Callsite:  "session.refusedControllerReport",
			Isolation: "stop only this controller; keep the model and its other controllers", Action: presentationdiag.Isolated,
			Cause: cause.Error(),
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Controller report: %v\n", err)
		}
	}
}
