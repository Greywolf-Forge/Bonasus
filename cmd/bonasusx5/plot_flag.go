package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type plotFlag struct {
	x, y int
	set  bool
}

func (v *plotFlag) String() string {
	if !v.set {
		return ""
	}
	return fmt.Sprintf("%d,%d", v.x, v.y)
}
func (v *plotFlag) Set(value string) error {
	a, b, found := strings.Cut(value, ",")
	x, ex := strconv.ParseInt(strings.TrimSpace(a), 10, 32)
	y, ey := strconv.ParseInt(strings.TrimSpace(b), 10, 32)
	if !found || ex != nil || ey != nil || x < 0 || y < 0 {
		return errors.New("plot requires non-negative X,Y coordinates")
	}
	v.x, v.y, v.set = int(x), int(y), true
	return nil
}
