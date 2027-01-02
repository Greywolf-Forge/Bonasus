// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"strings"
)

type effectTargetIssue struct {
	request, actual      string
	record               int
	ambiguous, wordBreak bool
}

func effectTargetKey(name string) string {
	name = strings.Trim(name, " ")
	i := len(name)
	for i > 0 && name[i-1] >= '0' && name[i-1] <= '9' {
		i--
	}
	if i == 0 || i == len(name) || name[i-1] != ' ' {
		return name
	}
	base := strings.TrimRight(name[:i], " ")
	if n := len(base); n == 0 || base[n-1] >= '0' && base[n-1] <= '9' {
		return name
	}
	return base + name[i:]
}

func effectTargetWordBreak(a, b string) bool {
	if len(a) < len(b) {
		a, b = b, a
	}
	if len(a) != len(b)+1 {
		return false
	}
	for i := 0; i < len(b); i++ {
		if a[i] == b[i] {
			continue
		}
		return i > 0 && i+1 < len(b) && a[i] == '_' &&
			'a' <= b[i-1] && b[i-1] <= 'z' && 'A' <= b[i] && b[i] <= 'Z' &&
			'a' <= b[i+1] && b[i+1] <= 'z' && a[i+1:] == b[i:]
	}
	return false
}

func (s *CurrentTree) FindEffectTargetAV(root int, name string) (int, error) {
	object, err := s.FindNamedAV(root, name)
	if err != nil || object >= 0 {
		return object, err
	}
	origin := s.nodes[root].origin
	if origin == nil || origin.extensionReport == nil {
		return -1, nil
	}
	trimmed := effectTargetKey(name)
	if trimmed == "" {
		return -1, nil
	}

	var candidate *plotCurrentAV
	ambiguous, wordBreak := false, false
	err = s.walkUnitAV(root, func(id int, node *plotCurrentAV) error {
		if !node.namePresent {
			return nil
		}
		same, err := unitASCIIEqual(effectTargetKey(node.record.Name), trimmed)
		if err != nil {
			return err
		}
		if !same {
			if !effectTargetWordBreak(name, node.record.Name) {
				return nil
			}
			wordBreak = true
		}
		if candidate != nil && candidate != node {
			ambiguous = true
		} else {
			object, candidate = id, node
		}
		return nil
	})
	if err != nil || candidate == nil {
		return -1, err
	}
	if ambiguous {
		origin.reportEffectTarget(effectTargetIssue{request: name, wordBreak: wordBreak, ambiguous: true})
		return -1, nil
	}
	if candidate.origin != origin {
		return -1, nil
	}
	origin.reportEffectTarget(effectTargetIssue{request: name, wordBreak: wordBreak, actual: candidate.record.Name, record: candidate.source})
	return object, nil
}

func (i *CurrentImport) reportEffectTarget(issue effectTargetIssue) {
	if i.effectNameIssues[issue] {
		return
	}
	if i.effectNameIssues == nil {
		i.effectNameIssues = make(map[effectTargetIssue]bool)
	}
	i.effectNameIssues[issue] = true
	reason := "normalizing ASCII padding"
	if issue.wordBreak {
		reason = "matching a word boundary"
	}
	if issue.ambiguous {
		i.extensionReport(fmt.Sprintf("Bonasus extension: %q EFFECT target %q is ambiguous after %s", i.rig.sourcePath, issue.request, reason))
		return
	}
	i.extensionReport(fmt.Sprintf("Bonasus extension: %q EFFECT target %q matched unique object #%d %q after %s", i.rig.sourcePath, issue.request, issue.record, issue.actual, reason))
}
