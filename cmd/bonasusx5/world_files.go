//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"bonasusx5/internal/async"
	"bonasusx5/internal/atomicfile"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/script"
	"bonasusx5/internal/session"
	"bonasusx5/internal/window"
)

func quickSlot(s *singlePlayerSaves) (string, error) {
	name, e := session.QuickSaveName(s.p)
	if e != nil {
		return "", e
	}
	if name == "." || !filepath.IsLocal(name) || filepath.Base(name) != name || strings.ContainsAny(name, "\\:\x00\r\n") {
		return "", fmt.Errorf("QUICKSAVE is not a filename component: %q", name)
	}
	if s.directory == "" {
		return "", fmt.Errorf("quick slot needs the active single-player save directory")
	}
	return filepath.Join(s.directory, "quick", name+".CivBeyondSwordSave"), nil
}

func filePrompt(rt *script.Runtime, text *gametext.Catalog, directory string, mode gfc.FileChooserMode) (window.FilePrompt, error) {
	t, err := gfc.ReadFileChooserText(text, mode)
	if err != nil {
		return window.FilePrompt{}, err
	}
	styles, err := rt.ScreenTheme()
	if err != nil {
		return window.FilePrompt{}, err
	}
	const extension = ".CivBeyondSwordSave"
	t.Filter += " (*" + extension + ")"
	return window.FilePrompt{Directory: directory, Folders: gfc.UserFolderRoot(directory), Extension: extension, Mode: mode, Save: mode == gfc.WorldSave, Text: &t, Styles: styles}, nil
}

type fileReply struct {
	prompt *window.FilePrompt
	path   string
}
type worldFiles struct {
	loader          playLoader
	next            *verifiedWorld
	prompt          atomic.Pointer[window.FilePrompt]
	replies         *async.Inbox[fileReply]
	retry           *window.FilePrompt
	pending         []session.FileRequest
	slot            int
	waitingForGroup bool
	saved           *liveSaveReport
	traceWorldLoad  bool
}

func (b *worldLink) fileError(s *singlePlayerSaves, e error) error {
	fmt.Fprintln(os.Stderr, e)
	p, err := filePrompt(s.rt, s.text, "", gfc.WorldLoad)
	if err != nil {
		return errors.Join(e, err)
	}
	p.Message = e.Error()
	b.files.prompt.Store(&p)
	return nil
}

func (b *worldLink) persistence(s *singlePlayerSaves) error {
	requests, e := session.TakeFileRequests(s.p)
	if e != nil {
		return e
	}
	b.files.pending = append(b.files.pending, requests...)
	for _, reply := range b.files.replies.Take() {
		matched := b.files.prompt.CompareAndSwap(reply.prompt, nil)
		if worldLoadTraceEnabled && b.files.traceWorldLoad {
			fields := map[string]any{"Path": reply.path, "Matched": matched, "HasPrompt": reply.prompt != nil}
			if reply.prompt != nil {
				fields["Mode"], fields["Save"], fields["Message"] = reply.prompt.Mode, reply.prompt.Save, reply.prompt.Message
			}
			observeWorldLoad("SDK", "reply-taken", fields)
		}
		if !matched {
			continue
		}
		if e := b.completeFileSelection(s, reply); e != nil {
			if err := b.fileError(s, e); err != nil {
				return err
			}
		}
	}
	for !b.files.waitingForGroup && b.files.next == nil && b.files.prompt.Load() == nil && len(b.files.pending) > 0 {
		r := b.files.pending[0]
		b.files.pending = b.files.pending[1:]
		switch r.Operation {
		case session.ChooseSave, session.ChooseLoad:
			directory, e := filepath.Abs(s.directory)
			if e == nil {
				e = os.MkdirAll(directory, 0700)
			}
			if e != nil {
				if err := b.fileError(s, e); err != nil {
					return err
				}
				continue
			}
			mode := gfc.WorldLoad
			if r.Operation == session.ChooseSave {
				mode = gfc.WorldSave
			}
			prompt, e := filePrompt(s.rt, s.text, directory, mode)
			if e == nil && prompt.Save {
				prompt.InitialName, e = session.SuggestedSaveName(s.p)
			}
			if e != nil {
				if err := b.fileError(s, e); err != nil {
					return err
				}
				continue
			}
			b.files.slot = r.Slot
			b.files.prompt.Store(&prompt)
			if worldLoadTraceEnabled && mode == gfc.WorldLoad {
				b.files.traceWorldLoad = true
				observeWorldLoad("SDK", "prompt-published", map[string]any{
					"Mode": prompt.Mode, "Directory": prompt.Directory, "Save": prompt.Save,
				})
			}
		case session.QuickLoad:
			slot, e := quickSlot(s)
			if e != nil {
				if err := b.fileError(s, e); err != nil {
					return err
				}
				continue
			}
			if err := b.beginLoad(slot); err != nil {
				return b.fileError(s, err)
			}
		case session.QuickSave:
			slot, e := quickSlot(s)
			if e == nil {
				e = os.MkdirAll(filepath.Dir(slot), 0700)
			}
			if e == nil {
				var report *liveSaveReport
				report, e = s.publishManual(slot, true, saveQuick)
				if e == nil {
					b.quickSave = report
				}
			}
			if e != nil {
				return b.fileError(s, fmt.Errorf("quick save: %w", e))
			}
		default:
			return fmt.Errorf("unsupported application file operation %d", r.Operation)
		}
	}
	return nil
}

func (b *worldLink) completeFileSelection(s *singlePlayerSaves, reply fileReply) error {
	prompt := reply.prompt
	if prompt.Message != "" {
		retry := b.files.retry
		b.files.retry = nil
		if retry == nil {
			return nil
		}
		if reply.path == "" || prompt.ConfirmPath == "" {
			b.files.prompt.Store(retry)
			return nil
		}
		if reply.path != prompt.ConfirmPath {
			return fmt.Errorf("save confirmation does not match the selected file")
		}
		saved, e := s.publishManual(reply.path, true, saveSelected)
		if e != nil {
			if errors.Is(e, atomicfile.ErrPublishedSync) {
				return e
			}
			fmt.Fprintf(os.Stderr, "save %s: %v\n", reply.path, e)
			return b.offerSaveRetry(s, retry, reply.path, false)
		}
		b.files.saved = saved
		return nil
	}
	if reply.path == "" {
		return nil
	}
	if !prompt.Save {
		return b.beginLoad(reply.path)
	}
	if b.files.slot == session.GroupSaveSlot {
		b.files.waitingForGroup = true
		err := session.SubmitGroupSave(s.p, filepath.Base(reply.path), func(name string) error {
			b.files.waitingForGroup = false
			path, e := groupSavePath(s.directory, s.isolatedDirectory, name)
			if e != nil {
				return e
			}
			if e = os.MkdirAll(filepath.Dir(path), 0700); e == nil {
				info, err := os.Lstat(filepath.Dir(path))
				if err != nil {
					return err
				}
				if !info.IsDir() {
					return fmt.Errorf("group save destination is not a directory")
				}
				saved, err := s.publishManual(path, false, saveGroup)
				return b.finishSelectedSave(s, prompt, path, saved, err)
			}
			return b.finishSelectedSave(s, prompt, path, nil, e)
		})
		if err != nil {
			b.files.waitingForGroup = false
		}
		return err
	}
	saved, e := s.publishManual(reply.path, false, saveSelected)
	return b.finishSelectedSave(s, prompt, reply.path, saved, e)
}

func groupSavePath(single string, isolated bool, name string) (string, error) {
	if single == "" || name == "." || !filepath.IsLocal(name) || filepath.Base(name) != name || strings.ContainsAny(name, "\\:\x00\r\n") {
		return "", errors.New("group save needs a directory and a filename")
	}
	base, e := filepath.Abs(single)
	if e != nil {
		return "", e
	}
	if !isolated {
		base = filepath.Dir(base)
	}
	return filepath.Join(base, "multi", name), nil
}

func (b *worldLink) finishSelectedSave(s *singlePlayerSaves, prompt *window.FilePrompt, path string, saved *liveSaveReport, e error) error {
	if e == nil {
		b.files.saved = saved
		return nil
	}

	if errors.Is(e, atomicfile.ErrPublishedSync) {
		return e
	}
	replacement := errors.Is(e, os.ErrExist)
	if replacement {
		info, inspectErr := os.Stat(path)
		if inspectErr != nil || !info.Mode().IsRegular() {
			replacement = false
		}
	}
	fmt.Fprintf(os.Stderr, "save %s: %v\n", path, e)
	return b.offerSaveRetry(s, prompt, path, replacement)
}

func (b *worldLink) offerSaveRetry(s *singlePlayerSaves, prompt *window.FilePrompt, path string, confirm bool) error {
	key := "TXT_KEY_LOADSAVE_FILE_CANT_CREATE"
	question := window.FilePrompt{Text: prompt.Text, Styles: prompt.Styles}
	if confirm {
		key = "TXT_KEY_OVERWRITE_FILE"
		question.ConfirmPath = path
	}
	title, e := s.text.Plain("TXT_KEY_SAVE_ERROR")
	if e != nil {
		return e
	}
	msg, e := s.text.Format(key, []gametext.Argument{{Text: path, IsText: true}})
	if e != nil {
		return e
	}
	question.MessageTitle, question.Message = title, msg
	retry := *prompt
	if b.files.slot == session.GroupSaveSlot {
		retry.InitialName = filepath.Base(path)
	} else {
		retry.Directory, retry.InitialName = filepath.Split(path)
	}
	b.files.retry = &retry
	b.files.prompt.Store(&question)
	return nil
}

func (b *worldLink) beginLoad(path string) error {
	if worldLoadTraceEnabled && b.files.traceWorldLoad {
		observeWorldLoad("SDK", "load-prepare-enter", map[string]any{"Path": path})
	}
	world, e := b.files.loader.prepare(path)
	if e != nil {
		if worldLoadTraceEnabled && b.files.traceWorldLoad {
			observeWorldLoad("SDK", "load-prepare-return", map[string]any{"Path": path, "Prepared": false, "Error": e.Error()})
		}
		return e
	}
	b.files.next = world
	if worldLoadTraceEnabled && b.files.traceWorldLoad {
		observeWorldLoad("SDK", "load-prepare-return", map[string]any{"Path": path, "Prepared": true, "Error": ""})
	}
	return nil
}
