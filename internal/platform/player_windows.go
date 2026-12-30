// SPDX-License-Identifier: MIT
package platform

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"bonasusx5/internal/playwatch"
)

const playerPipeEnv = "BONASUSX5_PLAYER_PIPES"

type playerRequest struct {
	Args, Env []string
	Inputs    map[string]syscall.Handle
}

var playerPipes = func() string {
	value := os.Getenv(playerPipeEnv)
	os.Unsetenv(playerPipeEnv)
	return value
}()

func requestPlayer(args, env []string, inputs map[string]*os.File) error {
	out, in, ok := strings.Cut(playerPipes, ",")
	w, err1 := strconv.ParseUint(out, 10, strconv.IntSize)
	r, err2 := strconv.ParseUint(in, 10, strconv.IntSize)
	if !ok || err1 != nil || err2 != nil || w == r || w == 0 || r == 0 {
		return errors.New("invalid player restart channel")
	}
	send := os.NewFile(uintptr(w), "restart request")
	receipt := os.NewFile(uintptr(r), "restart receipt")
	if send == nil || receipt == nil {
		return errors.New("missing player restart channel")
	}
	defer send.Close()
	defer receipt.Close()
	req := playerRequest{Args: args, Env: env, Inputs: make(map[string]syscall.Handle)}
	for k, f := range inputs {
		req.Inputs[k] = syscall.Handle(f.Fd())
	}
	if err := json.NewEncoder(send).Encode(req); err != nil {
		return err
	}
	var b [1]byte
	defer runtime.KeepAlive(inputs)
	if _, err := io.ReadFull(receipt, b[:]); err != nil {
		return fmt.Errorf("player restart receipt: %w", err)
	}
	if b[0] != 1 {
		return errors.New("launcher rejected player restart")
	}
	return nil
}

func RunPlayer(path, dir string, args, env []string, log io.Writer) error {
	req := &playerRequest{Args: args, Env: env}
	var inputs map[string]*os.File
	for req != nil {
		cmd := exec.Command(path, req.Args...)
		cmd.Dir = dir
		cmd.Stdout, cmd.Stderr = log, log
		cmd.Env = req.Env
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000}
		next, files, err := runPlayerHost(cmd, inputs)
		if err != nil {
			closePlayerInputs(files)
			return err
		}
		req, inputs = next, files
	}
	return nil
}

func closePlayerInputs(files map[string]*os.File) {
	for _, f := range files {
		f.Close()
	}
}

func runPlayerHost(cmd *exec.Cmd, inputs map[string]*os.File) (*playerRequest, map[string]*os.File, error) {
	observer := playwatch.Attach(cmd)
	defer observer.Close()
	receive, out, err := os.Pipe()
	if err != nil {
		closePlayerInputs(inputs)
		return nil, nil, err
	}
	in, ack, err := os.Pipe()
	if err == nil {
		err = startPlayer(cmd, inputs, out, in)
		in.Close()
	}
	out.Close()

	closePlayerInputs(inputs)
	if err != nil {
		receive.Close()
		if ack != nil {
			ack.Close()
		}
		return nil, nil, err
	}
	observer.Started(cmd.Process.Pid)
	req, files, err := receivePlayer(receive, cmd.Process.Pid)
	receive.Close()
	if req != nil && err == nil {
		_, err = ack.Write([]byte{1})
	}
	ack.Close()
	return req, files, errors.Join(err, cmd.Wait())
}

func startPlayer(cmd *exec.Cmd, inputs map[string]*os.File, out, in *os.File) error {
	w, err := inherit(cmd, out)
	if err != nil {
		return err
	}
	defer w.Close()
	r, err := inherit(cmd, in)
	if err != nil {
		return err
	}
	defer r.Close()
	cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%d,%d", playerPipeEnv, w.Fd(), r.Fd()))
	return startImage(cmd, inputs)
}

func receivePlayer(reader io.Reader, pid int) (*playerRequest, map[string]*os.File, error) {
	var req playerRequest
	err := json.NewDecoder(reader).Decode(&req)
	if err == io.EOF {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read player restart: %w", err)
	}
	if len(req.Args) == 0 {
		return nil, nil, errors.New("empty player restart")
	}
	if len(req.Inputs) == 0 {
		return &req, nil, nil
	}

	const processDupHandle = 0x0040
	from, err := syscall.OpenProcess(processDupHandle, false, uint32(pid))
	if err != nil {
		return nil, nil, err
	}
	defer syscall.CloseHandle(from)
	to, err := syscall.GetCurrentProcess()
	if err != nil {
		return nil, nil, err
	}
	files := make(map[string]*os.File)
	for k, raw := range req.Inputs {
		var h syscall.Handle
		if err := syscall.DuplicateHandle(from, raw, to, &h, 0, false, syscall.DUPLICATE_SAME_ACCESS); err != nil {
			return nil, files, fmt.Errorf("pin %s for next host: %w", k, err)
		}
		files[k] = os.NewFile(uintptr(h), k)
	}
	return &req, files, nil
}
