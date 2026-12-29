// SPDX-License-Identifier: MIT

package playerupdate

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
)

func unpack(data []byte, system string, dst io.Writer) error {
	player, magic := "Bonasus", "\x7fELF"
	if system == "windows" {
		player, magic = "Bonasus.exe", "MZ"
	}
	remaining := map[string]bool{player: true, "Bonasus-LICENSE.txt": true, "THIRD-PARTY.txt": true, "README-EN.txt": true, "README-PL.txt": true}
	member := func(name string, n int64, src io.Reader) error {
		if !remaining[name] || n < 1 || n > maxPlayer {
			return ErrIntegrity
		}
		delete(remaining, name)
		if name != player {
			if n > maxNotes {
				return ErrIntegrity
			}
			return nil
		}
		header := make([]byte, len(magic))
		if _, err := io.ReadFull(src, header); err != nil || string(header) != magic {
			return ErrIntegrity
		}
		if _, err := dst.Write(header); err != nil {
			return err
		}
		count, err := io.Copy(dst, io.LimitReader(src, n+1))
		if err != nil {
			return err
		}
		if count+int64(len(header)) != n {
			return ErrIntegrity
		}
		return nil
	}
	if system == "windows" {
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil || len(z.File) != len(remaining) {
			return ErrIntegrity
		}
		for _, f := range z.File {
			if !f.Mode().IsRegular() || f.UncompressedSize64 > maxPlayer {
				return ErrIntegrity
			}
			r, err := f.Open()
			if err != nil {
				return err
			}
			if err = errors.Join(member(f.Name, int64(f.UncompressedSize64), r), r.Close()); err != nil {
				return err
			}
		}
	} else {
		src := bytes.NewReader(data)
		g, err := gzip.NewReader(src)
		if err != nil {
			return err
		}
		defer g.Close()
		g.Multistream(false)
		tr := tar.NewReader(io.LimitReader(g, maxPlayer+4*maxNotes+1<<20))
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil || h.Typeflag != tar.TypeReg || h.Linkname != "" {
				return ErrIntegrity
			}
			if err = member(h.Name, h.Size, tr); err != nil {
				return err
			}
		}
		padding, err := io.ReadAll(io.LimitReader(g, 10241))
		if err != nil || len(padding) > 10240 || len(bytes.Trim(padding, "\x00")) != 0 || src.Len() != 0 {
			return ErrIntegrity
		}
	}
	if len(remaining) != 0 {
		return ErrIntegrity
	}
	return nil
}
