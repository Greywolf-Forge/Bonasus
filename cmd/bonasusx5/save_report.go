package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"

	"bonasusx5/internal/platform"
)

type saveReportMetadata struct {
	SDK *struct{ MapScript string }
}

func reportFlag(flags *flag.FlagSet) *int {
	reportFD := -1
	flags.Func("report-fd", "inherited writable regular-file descriptor for the JSON report; diagnostics keep standard I/O", func(value string) error {
		fd, e := strconv.Atoi(value)
		if e != nil || fd < 3 {
			return errors.New("--report-fd requires an inherited descriptor >= 3")
		}
		reportFD = fd
		return nil
	})
	return &reportFD
}

func openReportFD(fd int) (*os.File, error) {
	if fd < 3 {
		return nil, errors.New("report fd must be inherited, not standard I/O")
	}
	file := os.NewFile(uintptr(fd), "JSON report")
	if file == nil {
		return nil, errors.New("invalid report fd")
	}
	if err := platform.CheckWritable(file); err != nil {
		return nil, errors.Join(fmt.Errorf("report fd: %w", err), file.Close())
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.Join(errors.New("report fd must be a regular file"), err, file.Close())
	}
	return file, nil
}

type saveReportWriter struct {
	writer io.Writer
	left   int64
}

func (w *saveReportWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.left {
		return 0, errors.New("inspect-save report exceeds world byte budget")
	}
	n, err := w.writer.Write(p)
	w.left -= int64(n)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	return n, err
}

func decodeSaveReport(file *os.File, budget int64) (saveReportMetadata, error) {
	var metadata saveReportMetadata
	if budget <= 0 || budget == math.MaxInt64 {
		return metadata, errors.New("invalid inspect-save report byte budget")
	}
	info, err := file.Stat()
	if err != nil {
		return metadata, err
	}

	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > budget {
		return metadata, errors.New("inspect-save report must be a nonempty regular file within the world byte budget")
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return metadata, err
	}
	limited := &io.LimitedReader{R: file, N: budget + 1}
	decoder := json.NewDecoder(limited)
	if err = decoder.Decode(&metadata); err != nil {
		return metadata, fmt.Errorf("decode inspect-save report: %w", err)
	}
	var trailing json.RawMessage
	if err = decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			err = errors.New("duplicate inspect-save report")
		}
		return metadata, fmt.Errorf("inspect-save report must contain one JSON object and EOF: %w", err)
	}
	if limited.N == 0 {
		return metadata, errors.New("inspect-save report exceeds world byte budget")
	}
	if metadata.SDK == nil {
		return metadata, errors.New("inspect-save report is missing SDK result")
	}
	return metadata, nil
}

func runSaveReport(check *exec.Cmd, budget int64) (metadata saveReportMetadata, err error) {
	if budget <= 0 || budget == math.MaxInt64 {
		return metadata, errors.New("invalid inspect-save report byte budget")
	}
	if len(check.ExtraFiles) != 1 || check.ExtraFiles[0] == nil {
		return metadata, errors.New("inspect-save report requires the read-only save at fd3")
	}
	report, err := platform.Temporary("bonasusx5-inspect-report")
	if err != nil {
		return metadata, err
	}
	defer func() {
		if closeErr := report.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()

	if err = platform.RunReport(check, report); err != nil {
		return metadata, err
	}
	return decodeSaveReport(report, budget)
}
