package assets

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
)

func CreditsSource(civ string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(civ, "Beyond the Sword", "Civ4BeyondSword.exe"))
	if err != nil {
		return nil, err
	}
	var offset int
	switch got := fmt.Sprintf("%x", sha256.Sum256(b)); got {
	case "90dbdbdcbd6c631c9d575881d0241d9a2012b1a5957bacbe68212745da22174e":
		offset = 0x87db38
	case "3b392c8e64712f2532b05a1ea0f74e43ef5c4ccd51e8874b97b11386b835482d":
		offset = 0x834b98
	default:
		return nil, fmt.Errorf("unrecognized BTS credits source: SHA-256 %s", got)
	}
	start := b[offset:]
	end := bytes.IndexByte(start, 0)
	if end <= 0 {
		return nil, fmt.Errorf("invalid BTS credits string")
	}
	return bytes.Clone(start[:end]), nil
}
