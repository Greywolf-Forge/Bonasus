//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"strings"
)

type nativeMessageBacking struct {
	id       uint64
	name     string
	parent   *nativeMessageBacking
	children []*nativeMessageBacking
	receiver *nativeControlReceiver
}

func newNativeMessageBacking(parent *nativeMessageBacking, id uint64, name string, receiver *nativeControlReceiver) (*nativeMessageBacking, error) {
	if id == 0 || name == "." || name == ".." || strings.Contains(name, "/") ||
		(receiver != nil && (receiver.retired || receiver.backing != nil)) {
		return nil, errNativeMessageProfile
	}
	for ancestor := parent; ancestor != nil; ancestor = ancestor.parent {
		if ancestor.id == id {
			return nil, errors.New("native message backing repeats its ancestor")
		}
	}
	if parent != nil && name != "" {
		for _, child := range parent.children {
			if child.name == name {
				return nil, errors.New("native message backing name is not unique")
			}
		}
	}
	n := &nativeMessageBacking{id: id, name: name, parent: parent, receiver: receiver}
	if parent != nil {
		parent.children = append(parent.children, n)
	}
	if receiver != nil {
		receiver.backing = n
	}
	return n, nil
}

func (n *nativeMessageBacking) resolve(path string) *nativeMessageBacking {
	if path == "" {
		return nil
	}
	for _, part := range strings.Split(path, "/") {
		if n == nil || part == "" {
			return nil
		}
		switch part {
		case ".":
		case "..":
			n = n.parent
		default:
			var found *nativeMessageBacking
			for _, child := range n.children {
				if child.name == part {
					found = child
					break
				}
			}
			n = found
		}
	}
	return n
}

func nativeRelativeMessagePath(from, to *nativeMessageBacking) (string, error) {
	if from == nil || to == nil {
		return "", errNativeMessageProfile
	}
	ancestors := make(map[*nativeMessageBacking]int)
	for n, depth := from, 0; n != nil; n, depth = n.parent, depth+1 {
		if _, seen := ancestors[n]; seen {
			return "", errors.New("native message backing ancestry contains a cycle")
		}
		ancestors[n] = depth
	}
	var down []string
	seen := make(map[*nativeMessageBacking]bool)
	for n := to; n != nil; n = n.parent {
		if seen[n] {
			return "", errors.New("native message backing ancestry contains a cycle")
		}
		seen[n] = true
		if up, found := ancestors[n]; found {
			parts := make([]string, up, up+len(down))
			for i := range parts {
				parts[i] = ".."
			}
			for i := len(down) - 1; i >= 0; i-- {
				parts = append(parts, down[i])
			}
			if len(parts) == 0 {
				return ".", nil
			}
			return strings.Join(parts, "/"), nil
		}
		if n.name == "" {
			return "", errors.New("native message path requires an unnamed downward edge")
		}
		down = append(down, n.name)
	}
	return "", errors.New("native message path has no common Control ancestor")
}
