package main

import (
	"bonasusx5/internal/assets"
	"flag"
	"fmt"
	"strconv"
)

type languageChoice struct {
	ordinal  int32
	explicit bool
}

func (v *languageChoice) bind(flags *flag.FlagSet) {
	flags.Var(v, "language", "override CONFIG/Language with an active SDK language ordinal")
}
func (v *languageChoice) String() string {
	if !v.explicit {
		return "profile"
	}
	return strconv.FormatInt(int64(v.ordinal), 10)
}
func (v *languageChoice) Set(s string) error {
	n, e := strconv.ParseInt(s, 10, 32)
	if e != nil || n < 0 {
		return fmt.Errorf("invalid language ordinal %q", s)
	}
	v.ordinal = int32(n)
	v.explicit = true
	return nil
}
func (v languageChoice) resolve(c *assets.Catalog) int32 {
	if v.explicit {
		return v.ordinal
	}
	return c.Language()
}
