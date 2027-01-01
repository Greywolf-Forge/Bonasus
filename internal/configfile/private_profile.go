package configfile

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"bonasusx5/internal/atomicfile"
)

func readProfile(dir *os.Root, name string) ([]byte, os.FileInfo, error) {
	info, err := dir.Lstat(name)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, errors.New("private INI must be a regular file")
	}
	data, entry, err := readSelected(dir, name)
	if err == nil && !os.SameFile(info, entry) {
		return nil, nil, errors.New("private INI changed during read")
	}
	return data, entry, err
}

func ReadProfileInts(dir *os.Root, name, section string, keys []string) ([]int32, error) {
	var parser iniParser
	data, _, err := readProfile(dir, name)
	if err != nil {
		return nil, err
	}
	if err := parser.load(data); err != nil {
		return nil, err
	}
	out := make([]int32, len(keys))
	for i, key := range keys {
		value, found, err := parser.queryInt(section, key)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, nil
		}
		out[i] = value
	}
	return out, nil
}

func WriteProfileInts(dir *os.Root, name, section string, keys []string, values []int32) error {
	return updateProfileInts(dir, name, section, keys, values, false)
}

func SeedProfileInts(dir *os.Root, name, section string, keys []string, values []int32) error {
	return updateProfileInts(dir, name, section, keys, values, true)
}

func updateProfileInts(dir *os.Root, name, section string, keys []string, values []int32, defaults bool) error {
	text := make([]string, len(values))
	for i, value := range values {
		text[i] = strconv.FormatInt(int64(value), 10)
	}
	return updateProfileValues(dir, name, section, keys, text, defaults)
}

func SeedProfileValues(dir *os.Root, name, section string, keys, values []string) error {
	return updateProfileValues(dir, name, section, keys, values, true)
}

func updateProfileValues(dir *os.Root, name, section string, keys, values []string, defaults bool) error {
	if len(values) != len(keys) || len(keys) == 0 || section == "" || strings.ContainsAny(section, "[]\r\n\x00") {
		return errors.New("invalid private INI update")
	}
	input, info, err := readProfile(dir, name)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := iniText(input); err != nil {
		return err
	}
	updated := input
	for i, key := range keys {
		if key == "" || strings.ContainsAny(key, "=[];\r\n\x00") {
			return errors.New("invalid private INI key")
		}
		if strings.ContainsAny(values[i], "\r\n\x00") {
			return errors.New("invalid private INI value")
		}
		updated = putProfileValue(updated, section, key, values[i], defaults)
	}
	if len(updated) > maxSelectedBytes {
		return fmt.Errorf("private INI exceeds %d bytes", maxSelectedBytes)
	}
	if bytes.Equal(updated, input) {
		return nil
	}
	return atomicfile.Stage(dir, name, func(f *os.File) error {
		_, err := f.Write(updated)
		return err
	}, func(stage string) error {
		current, entry, err := readProfile(dir, name)
		if err != nil && !(info == nil && errors.Is(err, os.ErrNotExist)) {
			return err
		}
		if entry != nil && (info == nil || !os.SameFile(info, entry) || !bytes.Equal(current, input)) {
			return errors.New("private INI changed during update")
		}
		return dir.Rename(stage, name)
	})
}
