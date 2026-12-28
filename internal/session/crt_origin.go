// SPDX-License-Identifier: MIT

package session

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"bonasusx5/internal/crtlocale"
	"bonasusx5/internal/winnls"
)

var (
	ErrWindowsCRTProfile = errors.New("Windows CRT profile is not supported")
	ErrCRTFilePin        = errors.New("Windows CRT input does not match its file pin")
	ErrCRTProcessUnbound = errors.New("application CRT process input is not bound")
)

type WindowsActiveCodePage uint8

const (
	WindowsActiveCodePageUnknown WindowsActiveCodePage = iota
	WindowsActiveCodePageAbsent
)

type WindowsCRTProfile struct {
	systemLCID     uint32
	activeCodePage WindowsActiveCodePage
	ready          bool
}

func NewWindowsCRTProfile(systemLCID uint32, active WindowsActiveCodePage) (WindowsCRTProfile, error) {
	if active != WindowsActiveCodePageAbsent {
		return WindowsCRTProfile{}, ErrWindowsCRTProfile
	}
	return WindowsCRTProfile{systemLCID: systemLCID, activeCodePage: active, ready: true}, nil
}

type CRTFilePin struct {
	Bytes  int64
	SHA256 string
}

type CRTProcessFiles struct {
	OriginalImage string
	NLSDirectory  string
	Image         CRTFilePin
	Locale        CRTFilePin
	ANSI          CRTFilePin
	Sort          CRTFilePin
}

type CRTFileCustody struct {
	Path   string
	Bytes  int64
	SHA256 string
}

type CRTProcessCustody struct {
	SystemLCID     uint32
	ActiveCodePage WindowsActiveCodePage
	ACP            uint32
	Image          CRTFileCustody
	Locale         CRTFileCustody
	ANSI           CRTFileCustody
	Sort           CRTFileCustody
}

type CRTProcessInput struct {
	image   []byte
	origin  *crtlocale.ProcessOrigin
	custody CRTProcessCustody
	ready   bool
}

func (input *CRTProcessInput) Custody() (CRTProcessCustody, error) {
	if input == nil || !input.ready {
		return CRTProcessCustody{}, ErrCRTProcessUnbound
	}
	return input.custody, nil
}

func checkCRTFilePin(pin CRTFilePin) error {

	maxInt := int64(^uint(0) >> 1)
	digest, err := hex.DecodeString(pin.SHA256)
	if pin.Bytes <= 0 || pin.Bytes >= maxInt || err != nil || len(digest) != sha256.Size {
		return ErrCRTFilePin
	}
	return nil
}

func readCRTFile(root *os.Root, name string, pin CRTFilePin) (data []byte, custody CRTFileCustody, err error) {
	if err = checkCRTFilePin(pin); err != nil {
		return nil, custody, err
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, custody, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	info, err := file.Stat()
	if err != nil {
		return nil, custody, err
	}
	if !info.Mode().IsRegular() || info.Size() != pin.Bytes {
		return nil, custody, ErrCRTFilePin
	}
	data, err = io.ReadAll(io.LimitReader(file, pin.Bytes+1))
	if err != nil {
		return nil, custody, err
	}
	sum := sha256.Sum256(data)
	want, _ := hex.DecodeString(pin.SHA256)
	if int64(len(data)) != pin.Bytes || !bytes.Equal(sum[:], want) {
		return nil, custody, ErrCRTFilePin
	}
	physical, err := filepath.EvalSymlinks(filepath.Join(root.Name(), name))
	if err != nil {
		return nil, custody, err
	}
	actual, err := os.Stat(physical)
	if err != nil {
		return nil, custody, err
	}
	if !os.SameFile(info, actual) {
		return nil, custody, errors.New("Windows CRT input changed its physical file during loading")
	}
	custody = CRTFileCustody{Path: physical, Bytes: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
	return data, custody, nil
}

func openCRTInputRoot(name string) (*os.Root, error) {
	if name == "" {
		return nil, errors.New("Windows CRT input requires an explicit file directory")
	}
	absolute, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	physical, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return nil, err
	}
	return os.OpenRoot(physical)
}

func LoadCRTProcessInput(profile WindowsCRTProfile, files CRTProcessFiles) (input *CRTProcessInput, err error) {
	defer func() {
		if err != nil {
			input = nil
		}
	}()
	if !profile.ready || profile.activeCodePage != WindowsActiveCodePageAbsent {
		return nil, ErrWindowsCRTProfile
	}
	if files.OriginalImage == "" || files.NLSDirectory == "" {
		return nil, ErrCRTProcessUnbound
	}
	for _, pin := range []CRTFilePin{files.Image, files.Locale, files.ANSI, files.Sort} {
		if err := checkCRTFilePin(pin); err != nil {
			return nil, err
		}
	}
	nls, err := openCRTInputRoot(files.NLSDirectory)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, nls.Close()) }()
	custody := CRTProcessCustody{SystemLCID: profile.systemLCID, ActiveCodePage: profile.activeCodePage}
	localeBytes, localeCustody, err := readCRTFile(nls, "locale.nls", files.Locale)
	if err != nil {
		return nil, fmt.Errorf("load Windows locale data: %w", err)
	}
	custody.Locale = localeCustody
	locales, err := winnls.ParseLocaleData(localeBytes)
	if err != nil {
		return nil, fmt.Errorf("parse Windows locale data: %w", err)
	}
	acp, err := locales.DefaultANSI(profile.systemLCID)
	if err != nil {
		return nil, fmt.Errorf("select Windows system LCID %#x: %w", profile.systemLCID, err)
	}
	ansiBytes, ansiCustody, err := readCRTFile(nls, fmt.Sprintf("c_%d.nls", acp), files.ANSI)
	if err != nil {
		return nil, fmt.Errorf("load selected Windows ANSI data: %w", err)
	}
	custody.ANSI = ansiCustody
	codepage, err := winnls.ParseCodePage(ansiBytes)
	if err != nil {
		return nil, fmt.Errorf("parse selected Windows ANSI data: %w", err)
	}
	if codepage.Info().CodePage != acp {
		return nil, errors.New("selected Windows ANSI filename and table code page disagree")
	}
	sortBytes, sortCustody, err := readCRTFile(nls, "sortdefault.nls", files.Sort)
	if err != nil {
		return nil, fmt.Errorf("load Windows sort data: %w", err)
	}
	custody.Sort = sortCustody
	sort, err := winnls.ParseSort(sortBytes)
	if err != nil {
		return nil, fmt.Errorf("parse Windows sort data: %w", err)
	}
	origin, err := crtlocale.NewProcessOrigin(codepage, sort)
	if err != nil {
		return nil, fmt.Errorf("admit application CRT origin: %w", err)
	}
	selected, err := origin.GetACP()
	if err != nil {
		return nil, err
	}
	custody.ACP = selected
	imageRoot, err := openCRTInputRoot(filepath.Dir(files.OriginalImage))
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, imageRoot.Close()) }()
	image, imageCustody, err := readCRTFile(imageRoot, filepath.Base(files.OriginalImage), files.Image)
	if err != nil {
		return nil, fmt.Errorf("load original CRT image: %w", err)
	}
	custody.Image = imageCustody
	return &CRTProcessInput{image: image, origin: origin, custody: custody, ready: true}, nil
}
