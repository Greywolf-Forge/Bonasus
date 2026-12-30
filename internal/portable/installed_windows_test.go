// SPDX-License-Identifier: MIT

package portable

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestWindowsLauncherOptions(t *testing.T) {
	const file = "Zażółć 世界.CivBeyondSwordSave"
	path, err := filepath.Abs(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ args, want []string }{
		{nil, []string{"--renderer", "vulkan"}},
		{[]string{"--check"}, []string{"--check"}},
		{[]string{"--check", "--mod", "North", "--offline"}, []string{"--offline", "--check", "--mod", "North"}},
		{[]string{"--offline", file}, []string{"--offline", "--renderer", "vulkan", "--load", path}},
		{[]string{"--mod", "Test", "--check"}, []string{"--check", "--mod", "Test"}},
		{[]string{file}, []string{"--renderer", "vulkan", "--load", path}},
		{[]string{"--mod", "Realism Invictus", "--renderer=opengl", file},
			[]string{"--renderer", "opengl", "--mod", "Realism Invictus", "--load", path}},
		{[]string{"--renderer", "opengl", "--load", path}, []string{"--renderer", "opengl", "--load", path}},
	} {
		got, err := DropArguments(test.args)
		if err != nil || !slices.Equal(got, test.want) {
			t.Fatalf("launcher %q: %q, %v", test.args, got, err)
		}
		host, err := InstalledArguments(got)
		if err != nil || !slices.Equal(host, test.want) {
			t.Fatalf("host %q: %q, %v", got, host, err)
		}
	}
	for _, args := range [][]string{
		{"--renderer", "other"}, {"--load="}, {"--load", file, file}, {file, file},
		{"--load", path, "--load", path}, {"bad.save"}, {"--gamecore", "test.dll"},
		{"--civ4", "other"}, {"--check", file}, {"--check", "--renderer", "vulkan"},
		{"--check", "--load", file}, {"--failure-policy", "degrade"},
	} {
		if got, err := DropArguments(args); err == nil {
			t.Fatalf("launcher accepted %q: %q", args, got)
		}
	}
	if _, err := InstalledArguments([]string{file}); err == nil {
		t.Fatal("resolved a relative save against the runtime directory")
	}
}
