// SPDX-License-Identifier: MIT
package gamecore

import (
	"bytes"
	"crypto/sha256"
	"fmt"
)

type scriptPort struct {
	size          int
	input, output string
	edits         []struct{ from, to string }
}

func (p Provider) PortScript(source []byte) ([]byte, bool, error) {
	port := p.profile().scripts
	if port == nil || len(source) != port.size || fmt.Sprintf("%x", sha256.Sum256(source)) != port.input {
		return source, false, nil
	}
	result := source
	for i, edit := range port.edits {
		from := []byte(edit.from)
		if len(from) == 0 || bytes.Count(result, from) != 1 {
			return nil, false, fmt.Errorf("script port %s cannot locate edit %d", port.input, i)
		}
		result = bytes.Replace(result, from, []byte(edit.to), 1)
	}
	if fmt.Sprintf("%x", sha256.Sum256(result)) != port.output {
		return nil, false, fmt.Errorf("script port %s produced unexpected output", port.input)
	}
	return result, true, nil
}

var revolutionPort = scriptPort{
	size:   364656,
	input:  "c9a031c8d328042e4bf04bbf9c637e79bf353bbab91912da6d9abaeb74b80818",
	output: "613833305f0b8d9aa0389eeb9dcf02a504122db92fa366642c529eb179a1c3ba",
	edits: []struct{ from, to string }{
		{"joinPlayer.getID(), iRevoltIdx", "pPlayer.getID(), iRevoltIdx"},
		{"netUserData[2]\r\n\t\trevData = RevData.revObjectGetVal( pPlayer, 'RevoltDict' )[iRevoltIdx]",
			"netUserData[2]\r\n\t\trevoltDict = RevData.revObjectGetVal(pPlayer, 'RevoltDict')\r\n\t\trevData = revoltDict[iRevoltIdx]"},
		{"del revData.dict['iJoinPlayer']\r\n\t\t\tself.processRevolution(",
			"del revData.dict['iJoinPlayer']\r\n\t\t\tif not RevData.revObjectUpdateVal(pPlayer, 'RevoltDict', revoltDict):\r\n" +
				"\t\t\t\traise RuntimeError('failed to store revolt decision')\r\n\t\t\tself.processRevolution("},
	},
}
