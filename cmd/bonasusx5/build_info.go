// SPDX-License-Identifier: MIT

package main

import (
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"bonasusx5/internal/hostenv"
)

var (
	developmentVersion = "devel"
	buildEpoch         string
)

type buildInfo struct {
	version, date, target string
}

func (b buildInfo) displayVersion() string { return "Bonasus " + b.version }

func currentBuild() buildInfo {
	info, _ := debug.ReadBuildInfo()
	return describeBuild(info, os.Getenv(hostenv.PackageVersion), buildEpoch, runtime.GOOS, runtime.GOARCH)
}

func describeBuild(info *debug.BuildInfo, label, epoch, system, arch string) buildInfo {
	switch system {
	case "linux":
		system = "Linux"
	case "windows":
		system = "Windows"
	}
	if arch == "amd64" {
		arch = "x64"
	}
	b := buildInfo{version: developmentVersion, date: "—", target: system + " " + arch}
	if stamp, err := strconv.ParseInt(epoch, 10, 64); err == nil {
		b.date = time.Unix(stamp, 0).UTC().Format("2006-01-02 15:04 UTC")
	}
	var revision string
	var dirty bool
	if info != nil {
		for _, setting := range info.Settings {
			switch setting.Key {
			case "vcs.revision":
				revision = setting.Value[:min(8, len(setting.Value))]
			case "vcs.modified":
				dirty = setting.Value == "true"
			}
		}
	}

	if label != "" {
		b.version = label
		if revision != "" {
			for _, suffix := range []string{"-external", "-wip-external"} {
				if v, ok := strings.CutSuffix(label, "-"+revision+suffix); ok && v != "" {
					b.version = v
					dirty = dirty || suffix == "-wip-external"
					break
				}
			}
		}
	}
	if revision != "" {
		b.target += " · " + revision
	}
	if dirty {
		b.target += " WIP"
	}
	return b
}
