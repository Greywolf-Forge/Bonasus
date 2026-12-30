package save

import (
	"bonasusx5/internal/playwatch"

	"compress/zlib"
	"crypto/md5"
	"encoding/binary"
	"errors"
	"hash"
	"io"
	"math"
	"os"
	"path/filepath"

	"bonasusx5/internal/atomicfile"
)

var errPublishedSync = atomicfile.ErrPublishedSync

type wireWriter struct {
	out io.Writer
	err error
}

func (w *wireWriter) bytes(data []byte) {
	if w.err != nil || len(data) == 0 {
		return
	}
	var n int
	n, w.err = w.out.Write(data)
	if w.err == nil && n != len(data) {
		w.err = io.ErrShortWrite
	}
}
func (w *wireWriter) word(v uint32) {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	w.bytes(b[:])
}
func (w *wireWriter) field(b []byte) {
	if uint64(len(b)) > math.MaxUint32 {
		w.err = errors.New("save field exceeds its uint32 length")
		return
	}
	w.word(uint32(len(b)))
	w.bytes(b)
}

const worldChunkBytes = 65536

type worldChunks struct {
	file     *wireWriter
	sum      hash.Hash
	pending  [worldChunkBytes]byte
	n        int
	complete bool
}

func (c *worldChunks) flush() {
	if c.n != 0 {
		c.file.field(c.pending[:c.n])
		c.n = 0
	}
}
func (c *worldChunks) Write(b []byte) (int, error) {

	if c.complete {
		return len(b), nil
	}
	if c.file.err != nil {
		return 0, c.file.err
	}
	c.sum.Write(b)
	n := 0
	for n < len(b) {
		step := copy(c.pending[c.n:], b[n:])
		c.n += step
		n += step
		if c.n == len(c.pending) {
			c.flush()
			if c.file.err != nil {
				return n, c.file.err
			}
		}
	}
	return n, nil
}

func Encode(out io.Writer, e *Envelope, contribution []byte) error {
	if out == nil || e == nil || !ValidVersion(e.Version, len(e.RequiredMod) > 0) || len(e.InitCore) == 0 || len(e.World) == 0 {
		return errors.New("invalid BTS save inputs")
	}
	if len(contribution) == 0 || len(contribution) > len(e.InitCore) {
		return errors.New("missing or invalid SDK checksum contribution")
	}
	w := wireWriter{out: out}
	w.word(e.Version)
	w.field(e.RequiredMod)
	w.field(e.ModDigest)
	w.word(e.ChecksumWord)
	for _, f := range e.LockFields {
		w.field(f)
	}
	w.field(e.InitCore)
	w.word(0)
	if w.err != nil {
		return w.err
	}
	chunks := worldChunks{file: &w, sum: md5.New()}
	encoder := zlib.NewWriter(&chunks)
	_, err := encoder.Write(e.World)
	if err == nil {
		err = encoder.Flush()
	}
	if err == nil {
		chunks.flush()
		err = w.err
	}
	chunks.complete = true
	if err = errors.Join(err, encoder.Close()); err != nil {
		return err
	}
	w.word(0)
	w.field(e.Python)
	w.bytes(e.Interface)
	w.bytes([]byte{e.ChecksumFlag})
	if w.err != nil {
		return w.err
	}
	copyOfHeader := *e
	copy(copyOfHeader.CompressedMD5[:], chunks.sum.Sum(nil))
	rollup, err := copyOfHeader.rollup(contribution)
	if err != nil {
		return err
	}
	w.field([]byte(rollup))
	return w.err
}

func Publish(path string, e *Envelope, contribution []byte) error {
	return publish(path, func(w io.Writer) error { return Encode(w, e, contribution) })
}

func PublishFrom(path string, capture func() (*Envelope, []byte, error)) error {
	if capture == nil {
		return errors.New("missing live save producer")
	}
	return publish(path, captureWriter(capture))
}

func PublishNewFrom(path string, capture func() (*Envelope, []byte, error)) error {
	if capture == nil {
		return errors.New("missing live save producer")
	}
	return publishMode(path, captureWriter(capture), false)
}

func captureWriter(capture func() (*Envelope, []byte, error)) func(io.Writer) error {
	return func(w io.Writer) error {
		envelope, checksum, err := capture()
		if err != nil {
			return err
		}
		defer clear(checksum)
		defer playwatch.File.Enter(playwatch.SaveWrite).Leave()
		return Encode(w, envelope, checksum)
	}
}

func publish(path string, emit func(io.Writer) error) error {
	return publishMode(path, emit, true)
}

func publishMode(path string, emit func(io.Writer) error, replace bool) error {
	base := filepath.Base(path)
	if path == "" || base == "." || base == ".." || base == string(filepath.Separator) {
		return errors.New("invalid save destination")
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer root.Close()
	if replace {
		return publishAt(root, base, emit, nil)
	}
	return atomicfile.Create(root, base, func(f *os.File) error { return emit(f) })
}

func publishAt(root *os.Root, base string, emit func(io.Writer) error, beforeRename func() error) error {
	return stageAt(root, base, emit, func(name string) error {
		if beforeRename != nil {
			if e := beforeRename(); e != nil {
				return e
			}
		}
		return root.Rename(name, base)
	})
}

func stageAt(root *os.Root, base string, emit func(io.Writer) error, commit func(string) error) error {
	return atomicfile.Stage(root, base, func(f *os.File) error { return emit(f) }, commit)
}
