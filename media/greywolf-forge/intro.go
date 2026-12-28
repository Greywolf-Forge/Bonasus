package forge

import (
	"context"
	"embed"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"bonasusx5/internal/bink"
	"bonasusx5/internal/hostenv"
)

//go:embed intro-en.mp4 LICENSE.txt
var studio embed.FS

const (
	Name          = "Greywolf Forge"
	width, height = 1920, 1080
	fps, frames   = 30, 144
	rate          = 48000
	Duration      = frames * time.Second / fps
)

func Open(ctx context.Context, sel bink.Selection) (bink.Cursor, error) {
	args := []string{"-nostdin", "-v", "error", "-xerror", "-threads", "1",
		"-filter_threads", "1", "-protocol_whitelist", "pipe", "-f", "mov", "-i", "pipe:0"}
	switch sel.Streams {
	case bink.Video:
		args = append(args, "-map", "0:v:0", "-threads", "1", "-pix_fmt", "rgba", "-f", "rawvideo", "pipe:1")
	case bink.Audio:
		if sel.AudioTrack != 0 {
			return nil, errors.New("studio intro has one audio track")
		}

		args = append(args, "-map", "0:a:0", "-af", fmt.Sprintf("atrim=end_sample=%d", frames*rate/fps), "-f", "f32le", "pipe:1")
	default:
		return nil, errors.New("studio intro needs a single stream")
	}
	clip, err := studio.Open("intro-en.mp4")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	cmd, image, err := decoderCommand(ctx, args)
	if err != nil {
		cancel()
		clip.Close()
		return nil, err
	}
	if image != nil {
		defer image.Close()
	}
	cmd.Env = hostenv.Child()
	cmd.Stdin, cmd.Stderr = clip, os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		cancel()
		clip.Close()
		return nil, err
	}
	return &cursor{cmd: cmd, cancel: cancel, data: stdout, clip: clip, stream: sel.Streams}, nil
}

type cursor struct {
	cmd    *exec.Cmd
	cancel context.CancelFunc
	data   io.Reader
	clip   io.Closer
	stream bink.Streams
	frame  int
	pcm    [rate / fps * 2 * 4]byte
}

func (*cursor) Info() bink.Info {
	return bink.Info{Width: width, Height: height, Frames: frames, FrameRateNum: fps, FrameRateDen: 1,
		Duration: Duration, AudioTracks: []bink.AudioTrack{{SampleRate: rate, Channels: 2}}}
}

func (c *cursor) NextInto(ctx context.Context, spare bink.Sample) (bink.Sample, error) {
	if err := ctx.Err(); err != nil {
		return bink.Sample{}, err
	}
	if c.cmd == nil {
		return bink.Sample{}, io.EOF
	}
	if c.frame == frames {
		var extra [1]byte
		if _, err := io.ReadFull(c.data, extra[:]); err != io.EOF {
			return bink.Sample{}, fmt.Errorf("unexpected studio stream tail after %d frames", frames)
		}
		err := c.cmd.Wait()
		c.cmd = nil
		if err != nil {
			return bink.Sample{}, err
		}
		return bink.Sample{}, io.EOF
	}
	out := bink.Sample{Stream: c.stream, PTS: time.Duration(c.frame) * time.Second / fps}
	buf := c.pcm[:]
	if c.stream == bink.Video {
		const size = width * height * 4
		if cap(spare.RGBA) < size {
			spare.RGBA = make([]byte, size)
		}
		out.RGBA = spare.RGBA[:size]
		buf = out.RGBA
	}
	if _, err := io.ReadFull(c.data, buf); err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return bink.Sample{}, fmt.Errorf("studio frame %d: %w", c.frame, err)
	}
	if c.stream == bink.Audio {
		if cap(spare.Stereo) < len(buf)/4 {
			spare.Stereo = make([]float32, len(buf)/4)
		}
		out.Stereo = spare.Stereo[:len(buf)/4]
		if _, err := binary.Decode(buf, binary.LittleEndian, out.Stereo); err != nil {
			return bink.Sample{}, err
		}
	}
	c.frame++
	return out, nil
}

func (c *cursor) Close() error {
	c.cancel()
	if c.cmd != nil {

		_ = c.cmd.Wait()
		c.cmd = nil
	}
	return c.clip.Close()
}
