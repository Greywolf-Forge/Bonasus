// SPDX-License-Identifier: MIT

package playwatch

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	channelKey = "BONASUS_PROGRESS_CHANNEL"
	format     = 0x42534e5300000002
	recordSize = unsafe.Sizeof(record{})
)

func view(h syscall.Handle) (*record, error) {
	addr, err := syscall.MapViewOfFile(h, syscall.FILE_MAP_WRITE, 0, 0, recordSize)
	if err != nil {
		return nil, err
	}

	var region struct {
		Base, Allocation     unsafe.Pointer
		Access               uint32
		Partition            uint16
		Size                 uintptr
		State, Protect, Kind uint32
	}
	const committed = 0x1000
	n, _, _ := kernel32.NewProc("VirtualQuery").Call(addr, uintptr(unsafe.Pointer(&region)), unsafe.Sizeof(region))
	if n != unsafe.Sizeof(region) || uintptr(region.Base) != addr || region.Size < recordSize || region.State != committed || region.Protect != syscall.PAGE_READWRITE {
		syscall.UnmapViewOfFile(addr)
		return nil, syscall.EINVAL
	}
	return (*record)(region.Base), nil
}

func unmap(r *record) {
	syscall.UnmapViewOfFile(uintptr(unsafe.Pointer(r)))
}

func init() {
	text := os.Getenv(channelKey)
	if text == "" {
		return
	}
	os.Unsetenv(channelKey)
	raw, err := strconv.ParseUint(text, 10, strconv.IntSize)
	if err != nil || raw == 0 {
		return
	}
	h := syscall.Handle(raw)
	r, err := view(h)
	if err != nil {
		return
	}
	if r.magic != format {
		unmap(r)
		return
	}
	syscall.CloseHandle(h)
	current = r
}

type Observer struct {
	memory     *record
	handle     syscall.Handle
	log        *os.File
	quit, done chan struct{}
}

func Attach(cmd *exec.Cmd) *Observer {
	log, ok := cmd.Stderr.(*os.File)
	if !ok || log == nil {
		return nil
	}
	attrs := syscall.SecurityAttributes{InheritHandle: 1}
	attrs.Length = uint32(unsafe.Sizeof(attrs))
	h, err := syscall.CreateFileMapping(syscall.InvalidHandle, &attrs, syscall.PAGE_READWRITE, 0, uint32(recordSize), nil)
	if err != nil {
		fmt.Fprintln(log, "Bonasus progress channel unavailable", err)
		return nil
	}
	r, err := view(h)
	if err != nil {
		syscall.CloseHandle(h)
		fmt.Fprintln(log, "Bonasus progress mapping unavailable", err)
		return nil
	}
	r.magic = format
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	a := cmd.SysProcAttr
	a.AdditionalInheritedHandles = append(a.AdditionalInheritedHandles, h)
	env := cmd.Environ()
	cmd.Env = env[:0]
	for _, v := range env {
		k, _, _ := strings.Cut(v, "=")
		if !strings.EqualFold(k, channelKey) {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%d", channelKey, h))
	return &Observer{memory: r, handle: h, log: log}
}

func (o *Observer) Started(pid int) {
	if o == nil {
		return
	}
	syscall.CloseHandle(o.handle)
	o.handle = 0
	o.quit, o.done = make(chan struct{}), make(chan struct{})
	go o.run(pid)
}

func (o *Observer) Close() {
	if o == nil {
		return
	}
	if o.handle != 0 {
		syscall.CloseHandle(o.handle)
	}
	if o.quit != nil {
		close(o.quit)
		<-o.done
	}
	unmap(o.memory)
}

func (o *Observer) run(pid int) {
	defer close(o.done)
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	var m monitor
	var started, identified bool
	wine := syscall.NewLazyDLL("ntdll.dll").NewProc("wine_get_version").Find() == nil
	write := func(row event) {
		row.Type = "BonasusWatch"
		row.PID = pid
		row.Wine = wine
		row.Time = time.Now().UTC().Format(time.RFC3339Nano)
		if row.Status == "delay" || row.Status == "still-waiting" || row.Status == "unresponsive" || row.Status == "still-unresponsive" {
			row.processInfo()
		}
		if data, err := json.Marshal(row); err == nil {
			o.log.Write(append(data, '\n'))
		}
	}
	for {
		ended := false
		select {
		case <-o.quit:
			ended = true
		case <-tick.C:
		}
		x := o.memory.read()
		if !ended {
			x.Win32 = windowHealth(pid, x.Thread)
		}
		if x.Thread != 0 && !started {
			started = true
			write(event{Channel: "window", Status: "tracking", sample: x})
		}
		if n := o.memory.deviceSize.Load(); started && !identified && n > 0 && n <= uint32(len(o.memory.device)) {
			identified = true
			write(event{Channel: "window", Status: "renderer", Adapter: string(o.memory.device[:n]), sample: x})
		}
		m.observe(time.Now(), x, ended, write)
		if ended {
			return
		}
	}
}

var (
	kernel32     = syscall.NewLazyDLL("kernel32.dll")
	openThread   = kernel32.NewProc("OpenThread")
	ownerProcess = kernel32.NewProc("GetProcessIdOfThread")
	threadTimes  = kernel32.NewProc("GetThreadTimes")
	guiInfo      = user32.NewProc("GetGUIThreadInfo")
)

func cpuTime(k, u syscall.Filetime) *int64 {
	ticks := (uint64(k.HighDateTime)<<32 | uint64(k.LowDateTime)) + (uint64(u.HighDateTime)<<32 | uint64(u.LowDateTime))
	n := int64(ticks / 10000)
	return &n
}

func (e *event) processInfo() {
	const queryLimitedInformation = 0x1000
	var start, end, k, u syscall.Filetime
	if h, err := syscall.OpenProcess(queryLimitedInformation, false, uint32(e.PID)); err == nil {
		if syscall.GetProcessTimes(h, &start, &end, &k, &u) == nil {
			e.ProcessMS = cpuTime(k, u)
		}
		syscall.CloseHandle(h)
	}
	const queryThread = 0x0800
	h, _, _ := openThread.Call(queryThread, 0, uintptr(e.Thread))
	if h == 0 {
		return
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	pid, _, _ := ownerProcess.Call(h)
	if pid != uintptr(e.PID) {
		return
	}
	if ok, _, _ := threadTimes.Call(h, uintptr(unsafe.Pointer(&start)), uintptr(unsafe.Pointer(&end)),
		uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&u))); ok != 0 {
		e.ThreadMS = cpuTime(k, u)

		e.CPUInconsistent = e.ProcessMS != nil && *e.ProcessMS < *e.ThreadMS
	}
	var gui struct {
		Size, Flags uint32
		Windows     [6]uintptr
		Caret       [4]int32
	}
	gui.Size = uint32(unsafe.Sizeof(gui))
	if ok, _, _ := guiInfo.Call(uintptr(e.Thread), uintptr(unsafe.Pointer(&gui))); ok != 0 {
		e.GUIFlags = &gui.Flags
	}
}
