// SPDX-License-Identifier: MIT
package gfc

import (
	"fmt"
	"strings"

	"bonasusx5/internal/gametext"
)

type FileChooserMode uint8

const (
	MenuLoad FileChooserMode = iota
	WorldLoad
	WorldSave
)

type FileChooserText struct {
	Title, Confirm, Cancel, Filter     string
	Folder, Name, Type, Size, Modified string
	Warning, FileNotExist              string
}

func ReadFileChooserText(t *gametext.Catalog, mode FileChooserMode) (FileChooserText, error) {
	var v FileChooserText
	if t == nil || mode > WorldSave {
		return v, fmt.Errorf("invalid file chooser catalog or operation")
	}
	title := []string{"TXT_KEY_MAIN_MENU_CHOOSE_GAME_LOAD", "TXT_KEY_LOAD_FILE", "TXT_KEY_MAIN_MENU_SAVE_GAME_TITLE"}[mode]
	for _, f := range []struct {
		key, initial string
		dst          *string
	}{
		{title, "", &v.Title}, {"TXT_KEY_MAIN_MENU_OK", "", &v.Confirm}, {"TXT_KEY_MAIN_MENU_LOADSAVE_CANCEL", "", &v.Cancel},
		{"TXT_KEY_MAIN_MENU_LOADSAVE_GAME_FOLDER", "Folder", &v.Folder},
		{"TXT_KEY_MAIN_MENU_LOADSAVE_FILE_NAME", "File name", &v.Name},
		{"TXT_KEY_MAIN_MENU_LOADSAVE_FILETYPE", "File type", &v.Type},
		{"TXT_KEY_MAIN_MENU_LOADSAVE_SIZE", "Size", &v.Size},
		{"TXT_KEY_MAIN_MENU_LOADSAVE_MODIFIED", "Modified", &v.Modified},
		{"TXT_KEY_MISC_WARNING", "", &v.Warning},
		{"TXT_KEY_LOADSAVE_FILE_NOT_EXIST", "", &v.FileNotExist},
	} {
		if _, ok := t.Lookup(f.key); !ok {
			return FileChooserText{}, fmt.Errorf("missing file chooser text %s", f.key)
		}
		value, err := t.Plain(f.key)
		if err != nil {
			return FileChooserText{}, err
		}
		if value == "" {
			value = f.initial
		}
		*f.dst = value
	}
	v.Filter = "Saves"
	if mode == MenuLoad {
		v.Title = strings.ToUpper(v.Title)
		if _, ok := t.Lookup("TXT_KEY_SAVE_EXTENSION_DESC"); !ok {
			return FileChooserText{}, fmt.Errorf("missing file chooser filter description")
		}
		var err error
		v.Filter, err = t.Plain("TXT_KEY_SAVE_EXTENSION_DESC")
		if err != nil {
			return FileChooserText{}, err
		}
	}
	return v, nil
}
