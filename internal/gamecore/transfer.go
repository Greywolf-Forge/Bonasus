//go:build (linux || windows) && amd64 && cgo && bts319

package gamecore

/*
#cgo CXXFLAGS: -std=c++17
#cgo linux LDFLAGS: -ldl -lm
#include "abi.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/platform"
)

type streams struct {
	input         io.Reader
	output        io.Writer
	err           error
	reads, writes uint64
}

//export x5GoTransfer
func x5GoTransfer(token C.uintptr_t, data unsafe.Pointer, length C.size_t, write C.int) (status C.int) {
	s := cgo.Handle(token).Value().(*streams)
	defer func() {
		if reason := recover(); reason != nil {
			s.err = fmt.Errorf("panic in Go stream: %v", reason)
			status = -1
		}
	}()
	if uint64(length) > uint64(^uint(0)>>1) {
		s.err = errors.New("stream size exceeds addressable Go memory")
		return -1
	}

	buf := unsafe.Slice((*byte)(data), int(length))
	if write != 0 {
		s.writes++
		var n int
		n, s.err = s.output.Write(buf)
		if n != len(buf) && s.err == nil {
			s.err = io.ErrShortWrite
		}
	} else {
		s.reads++
		_, s.err = io.ReadFull(s.input, buf)
	}
	if s.err != nil {
		return -1
	}
	return 0
}

func checkFPU(f C.x5_fpu) (FPU, error) {
	profile := FPU{
		HostCW: uint16(f.host_cw), SDKCW: uint16(f.sdk_cw), CallbackCW: uint16(f.callback_cw), RestoredCW: uint16(f.restored_cw),
		HostMXCSR: uint32(f.host_mxcsr), CallbackMXCSR: uint32(f.callback_mxcsr), RestoredMXCSR: uint32(f.restored_mxcsr),
	}
	if profile.SDKCW != 0x007f || profile.HostCW != profile.CallbackCW || profile.HostCW != profile.RestoredCW ||
		profile.HostMXCSR != profile.CallbackMXCSR || profile.HostMXCSR != profile.RestoredMXCSR {
		return profile, fmt.Errorf("FPU did not round-trip: %+v", profile)
	}
	return profile, nil
}

func WithProvider(path string, use func(Provider) error) (ProviderEvidence, error) {
	return withPinnedProvider(path, use, qualifiedImages(applicationOperation)...)
}

func WithCoreDataProvider(path string, use func(Provider) error) (ProviderEvidence, error) {
	return withPinnedProvider(path, use, qualifiedImages(dataOperation)...)
}

func CheckRules(rules, native string, dataOnly, preflight bool) error {
	op := applicationOperation
	if dataOnly {
		op = dataOperation
	}
	return checkRules(rules, native, op, preflight)
}

func CheckMenuRules(rules, native string) error {
	op := applicationOperation
	if IsolatedCampaign(rules) {
		op = campaignOperation
	}
	if err := checkRules(rules, native, op, true); err != nil {
		return err
	}
	return checkAdapter(identifyRules(rules))
}

func (s Selection) CheckMenu() error {
	if s.Authored() {
		return s.checkAuthor()
	}
	return CheckMenuRules(s.Rules, s.Native)
}

func checkRules(rules, native string, op operation, preflight bool) error {
	pair := identifyRules(rules)
	allowed := pair.operations&op != 0
	if op == campaignOperation && native == "" {
		allowed = false
	}
	if native != "" && pair.image != "" && (preflight || !allowed) {
		f, err := os.Open(native)
		if err != nil {
			return err
		}
		defer f.Close()
		digest, err := hashFile(f)
		if err != nil {
			return err
		}
		if !ApprovedImage(pair.image, native, digest) {
			return fmt.Errorf("%w %s for rules DLL %s", errImageMismatch, digest, rules)
		}
	}
	if !allowed {
		reason := "unknown rules DLL"
		switch {
		case native == "":
			reason = "missing native port"
		case pair.requiredBindings != "":
			reason = "missing host bindings: " + pair.requiredBindings
		case pair.operations&dataOperation != 0:
			reason = "verified native port supports data inspection only"
		case pair.image != "":
			reason = "verified native port requires a separate host ABI adapter"
		}
		return fmt.Errorf("no matching qualified x64 provider for rules DLL %s (%s)", rules, reason)
	}
	return nil
}

func RulesDataProvider(rules string) (ProviderOpener, error) {
	pair := identifyRules(rules)
	if pair.operations&dataOperation == 0 {
		return nil, fmt.Errorf("no qualified data provider for rules DLL %s", rules)
	}
	image := pair.image
	return func(path string, use func(Provider) error) (ProviderEvidence, error) {
		return withPinnedProvider(path, use, image)
	}, nil
}

func CampaignProvider(rules string) (ProviderOpener, error) {
	pair := identifyRules(rules)
	if pair.operations&campaignOperation == 0 {
		return nil, fmt.Errorf("no campaign adapter for rules DLL %s", rules)
	}
	return func(path string, use func(Provider) error) (ProviderEvidence, error) {
		return withPinnedProvider(path, use, pair.image)
	}, nil
}

func (s Selection) Campaign() (ProviderOpener, error) {
	if !s.Authored() {
		return CampaignProvider(s.Rules)
	}
	if err := s.checkAuthor(); err != nil {
		return nil, err
	}
	return func(path string, use func(Provider) error) (ProviderEvidence, error) {
		return withAdmittedProvider(path, use, func(digest string) (string, error) {
			if path != s.Native || digest != s.local.pkg.Image {
				return "", fmt.Errorf("file differs from approved local GameCore %s", s.local.Key())
			}
			if err := s.checkAuthor(); err != nil {
				return "", err
			}
			return s.local.pair.image, nil
		})
	}, nil
}

func withPinnedProvider(path string, use func(Provider) error, pins ...string) (ProviderEvidence, error) {
	return withAdmittedProvider(path, use, func(digest string) (string, error) {
		for _, pin := range pins {
			if ApprovedImage(pin, path, digest) {
				return pin, nil
			}
		}
		return "", fmt.Errorf("unqualified GameCore SHA-256 %s", digest)
	})
}

func withAdmittedProvider(path string, use func(Provider) error, admit func(string) (string, error)) (result ProviderEvidence, err error) {
	result.Terminal = TerminalNotStarted
	if use == nil {
		return result, errors.New("missing provider client")
	}
	f, err := platform.OpenImage(path)
	if err != nil {
		return result, err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return result, err
	}
	if !stat.Mode().IsRegular() {
		return result, errors.New("GameCore must be a regular file")
	}
	result.SHA256Before, err = hashFile(f)
	if err != nil {
		return result, err
	}
	contract, err := admit(result.SHA256Before)
	if err != nil {
		return result, err
	}
	defer func() {
		after, hashErr := hashFile(f)
		result.SHA256After = after
		if hashErr == nil && after != result.SHA256Before {
			hashErr = errors.New("pinned SDK changed during use")
		}
		final, pathErr := os.Stat(path)
		if pathErr == nil && !os.SameFile(stat, final) {
			pathErr = errors.New("SDK path was replaced during use")
		}
		err = errors.Join(err, hashErr, pathErr)
	}()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err = bindAdapter((Provider{ImageSHA256: contract}).profile()); err != nil {
		return result, err
	}
	resident, err := residentImage(f)
	if err != nil {
		return result, err
	}
	var diag [512]C.char
	var mapped C.x5_mapping
	result.Terminal = TerminalUnknown
	core := C.x5_v1_open(C.x5_file(resident), &mapped, &diag[0], C.size_t(len(diag)))
	if core == nil {
		return result, errors.New(C.GoString(&diag[0]))
	}
	defer func() {
		if C.x5_v1_close(core, &diag[0], C.size_t(len(diag))) == 0 {
			result.Terminal = TerminalComplete
		} else {
			err = errors.Join(err, errors.New(C.GoString(&diag[0])))
		}
	}()
	actual, err := imagePath(f)
	if err != nil {
		return result, err
	}
	result.Provider = Mapping{Path: actual, DeviceMajor: uint64(mapped.major), DeviceMinor: uint64(mapped.minor), Inode: uint64(mapped.inode)}
	return result, use(Provider{ImageSHA256: result.SHA256Before, contract: contract, Handle: C.x5_v1_handle(core), Base: C.x5_v1_base(core), core: unsafe.Pointer(core), identity: new(byte)})
}

func TransferRandom(path string, input io.Reader, output io.Writer) (result Observation, err error) {
	if input == nil || output == nil {
		return result, errors.New("both stream endpoints are required")
	}
	result.ProviderEvidence, err = withPinnedProvider(path, func(p Provider) error {
		core := (*C.x5_core)(p.core)
		var diag [512]C.char
		if C.x5_v1_random_create(core, &diag[0], C.size_t(len(diag))) != 0 {
			return errors.New(C.GoString(&diag[0]))
		}

		s := &streams{input: input, output: output}
		token := cgo.NewHandle(s)
		defer token.Delete()
		defer func() { result.ReadCalls = s.reads; result.WriteCalls = s.writes }()
		var fpu C.x5_fpu
		if C.x5_v1_random_read(core, C.uintptr_t(token), &fpu, &diag[0], C.size_t(len(diag))) != 0 {
			return errors.Join(errors.New(C.GoString(&diag[0])), s.err)
		}
		result.FPU, err = checkFPU(fpu)
		if err != nil {
			return err
		}
		var seed C.uint32_t
		if C.x5_v1_random_seed(core, &seed, &diag[0], C.size_t(len(diag))) != 0 {
			return errors.New(C.GoString(&diag[0]))
		}
		result.Seed = uint32(seed)
		if C.x5_v1_random_write(core, C.uintptr_t(token), &fpu, &diag[0], C.size_t(len(diag))) != 0 {
			return errors.Join(errors.New(C.GoString(&diag[0])), s.err)
		}
		_, err = checkFPU(fpu)
		return err
	}, qualifiedImages(streamOperation)...)
	return result, err
}
