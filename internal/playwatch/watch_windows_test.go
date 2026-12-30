// SPDX-License-Identifier: MIT

package playwatch

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestLauncherReportsNativeWaitWithoutCrash(t *testing.T) {
	const key = "BONASUS_TEST_NATIVE_WAIT"
	if os.Getenv(key) == "child" {
		runtime.LockOSThread()
		if current == nil || os.Getenv(channelKey) != "" {
			t.Fatal("missing or forwarded progress channel")
		}
		id, _, _ := kernel32.NewProc("GetCurrentThreadId").Call()
		OpenWindow(int(id), true)
		Device("Test adapter")
		Device("Ignored")
		Screen.Mark(World)
		Turn(57)
		sim := Simulation.Enter(Update)
		scope := Display.Enter(Iteration)
		kernel32.NewProc("Sleep").Call(6900)
		scope.Leave()
		Iterated()
		sim.Leave()
		if current.stages[Simulation].Load()&255 != 0 {
			t.Fatal("stale simulation state")
		}
		time.Sleep(time.Second)
		CloseWindow()
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "Bonasus-test.log")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cmd := exec.Command(exe, "-test.run=^TestLauncherReportsNativeWaitWithoutCrash$")
	cmd.Env = append(os.Environ(), key+"=child", channelKey+"=0")
	cmd.Stdout, cmd.Stderr = f, f
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000}
	watch := Attach(cmd)
	if watch == nil {
		t.Fatal("no launcher observer")
	}
	if err = cmd.Start(); err != nil {
		watch.Close()
		t.Fatal(err)
	}
	watch.Started(cmd.Process.Pid)
	err = cmd.Wait()
	watch.Close()
	content, readErr := os.ReadFile(path)
	if err != nil || readErr != nil {
		t.Fatalf("%v %v %s", err, readErr, content)
	}
	seen := map[string]bool{}
	for line := range bytes.Lines(content) {
		var e event
		if json.Unmarshal(line, &e) != nil || e.Type != "BonasusWatch" {
			continue
		}
		if e.Status == "renderer" && e.Adapter != "Test adapter" {
			t.Fatalf("bad device %q", e.Adapter)
		}
		if e.Status == "progress" && e.Iterations == 0 {
			t.Fatalf("missing progress counter %s", line)
		}
		seen[e.Channel+"/"+e.Status] = true
		if e.Status == "delay" && (e.PID != cmd.Process.Pid || e.Thread == 0 || e.Display != "godot.iteration" || e.Simulation != "gamecore.update" || e.Turn == nil || *e.Turn != 57 || e.ProcessMS == nil || e.Elapsed < 5000) {
			t.Fatalf("bad observation %s", line)
		}
	}
	for _, key := range []string{"window/tracking", "window/renderer", "window/delay", "simulation/delay", "window/progress", "simulation/progress"} {
		if !seen[key] {
			t.Errorf("missing %s in %s", key, content)
		}
	}
	t.Logf("log %s", content)
}

func TestWindowProbeVisibilityAndOwnership(t *testing.T) {
	if os.Getenv("BONASUS_TEST_DESKTOP") != "1" {
		t.Skip("requires isolated Windows desktop")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	id, _, _ := kernel32.NewProc("GetCurrentThreadId").Call()
	thread := uint32(id)
	pid := os.Getpid()
	if windowHealth(pid, 0) != nil {
		t.Fatal("no thread yet")
	}
	class, err := syscall.UTF16PtrFromString("STATIC")
	if err != nil {
		t.Fatal(err)
	}
	const popup = 0x80000000
	const noActivate = 0x08000000
	hwnd, _, err := user32.NewProc("CreateWindowExW").Call(noActivate, uintptr(unsafe.Pointer(class)), 0, popup, 0, 0, 1, 1, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatal(err)
	}
	defer user32.NewProc("DestroyWindow").Call(hwnd)
	if s := windowHealth(pid, thread); s == nil || s.Visible != 0 || s.Hung != 0 {
		t.Fatalf("hidden %+v", s)
	}
	const showNoActivate = 4
	user32.NewProc("ShowWindow").Call(hwnd, showNoActivate)
	if s := windowHealth(pid, thread); s == nil || s.Visible != 1 {
		t.Fatalf("shown %+v", s)
	}
	if s := windowHealth(pid+1, thread); s == nil || s.Visible != 0 || s.Hung != 0 {
		t.Fatalf("foreign %+v", s)
	}
	user32.NewProc("ShowWindow").Call(hwnd, 0)
	if s := windowHealth(pid, thread); s == nil || s.Visible != 0 {
		t.Fatalf("hidden again %+v", s)
	}
}
