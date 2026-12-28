//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"bonasusx5/internal/window"
)

var mapPointRequests, mapPointRequestError = parseMapPointRequests(os.Getenv("X5_TRACE_MAP_POINT"))

func parseMapPointRequests(value string) ([][2]int, error) {
	if value == "" {
		return nil, nil
	}
	items := strings.Split(value, ";")
	plots := make([][2]int, 0, len(items))
	seen := make(map[[2]int]struct{}, len(items))
	for index, item := range items {
		if strings.TrimSpace(item) == "" {
			return nil, fmt.Errorf("X5_TRACE_MAP_POINT item %d is empty", index)
		}
		parts := strings.Split(item, ",")
		if len(parts) != 2 {
			return nil, fmt.Errorf("X5_TRACE_MAP_POINT item %d requires x,y", index)
		}
		var plot [2]int
		for i, part := range parts {
			n, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil {
				return nil, fmt.Errorf("X5_TRACE_MAP_POINT item %d coordinate %d: %w", index, i, err)
			}
			plot[i] = n
		}
		if _, exists := seen[plot]; exists {
			return nil, fmt.Errorf("X5_TRACE_MAP_POINT duplicate point %d,%d", plot[0], plot[1])
		}
		seen[plot] = struct{}{}
		plots = append(plots, plot)
	}
	return plots, nil
}

type mapPointTrace struct {
	plots [][2]int
	last  map[[2]int]string
}

func newMapPointTrace() (*mapPointTrace, error) {
	if mapPointRequestError != nil {
		return nil, mapPointRequestError
	}
	if mapPointRequests == nil {
		return nil, nil
	}
	return &mapPointTrace{plots: mapPointRequests, last: make(map[[2]int]string, len(mapPointRequests))}, nil
}

func (p *mapPointTrace) observe(land *window.Land) error {

	for _, plot := range p.plots {
		value, observeErr := land.ObserveMapPoint(plot)
		raw, err := json.Marshal(value)
		if err != nil {
			return errors.Join(observeErr, err)
		}
		line := string(raw)
		if line != p.last[plot] {
			if _, err := fmt.Fprintf(os.Stderr, "X5_MAP_POINT %s\n", raw); err != nil {
				return errors.Join(observeErr, err)
			}
			p.last[plot] = line
		}

		if observeErr != nil {
			return observeErr
		}
	}
	return nil
}
