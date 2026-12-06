package main

import (
	"encoding/xml"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

// encodeCharacter writes the standalone document for one character.
func encodeCharacter(w io.Writer, c *Character) error {
	if _, err := io.WriteString(w, "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"); err != nil {
		return err
	}
	if _, err := io.WriteString(w, "<root version=\"3.1\" release=\"7|CoreRPG:3\">\n"); err != nil {
		return err
	}
	if _, err := io.WriteString(w, "\t<character>\n"); err != nil {
		return err
	}

	enc := xml.NewEncoder(w)

	var (
		inSkillList      bool
		currentSkillProf int
		currentSkillStat string
		lastStartTag     string
	)

	if len(c.Tokens) > 2 {
		for _, t := range c.Tokens[1 : len(c.Tokens)-1] {
			switch token := t.(type) {
			case xml.StartElement:
				lastStartTag = token.Name.Local
				if token.Name.Local == "skilllist" {
					inSkillList = true
				}
				if err := enc.EncodeToken(t); err != nil {
					return err
				}
			case xml.EndElement:
				if err := enc.EncodeToken(t); err != nil {
					return err
				}
				if inSkillList && token.Name.Local == "stat" {
					abilityBonus := c.AbilityBonuses[currentSkillStat]
					total := abilityBonus + (currentSkillProf * c.ProfBonus)
					if err := enc.Flush(); err != nil {
						return err
					}
					if _, err := fmt.Fprintf(w, "\n\t\t\t\t\t<total type=\"number\">%d</total>", total); err != nil {
						return err
					}
				}
				if token.Name.Local == "skilllist" {
					inSkillList = false
				}
			case xml.CharData:
				if inSkillList {
					if lastStartTag == "prof" {
						fmt.Sscanf(string(token), "%d", &currentSkillProf)
					} else if lastStartTag == "stat" {
						currentSkillStat = strings.TrimSpace(string(token))
					}
				}
				if err := enc.Flush(); err != nil {
					return err
				}
				s := string(token)
				s = strings.ReplaceAll(s, "\r", "\n")
				s = strings.ReplaceAll(s, "&", "&amp;")
				s = strings.ReplaceAll(s, "<", "&lt;")
				s = strings.ReplaceAll(s, ">", "&gt;")
				if _, err := io.WriteString(w, s); err != nil {
					return err
				}
			default:
				if err := enc.EncodeToken(t); err != nil {
					return err
				}
			}
		}
	}

	if err := enc.Flush(); err != nil {
		return err
	}
	if _, err := io.WriteString(w, "\n\t</character>\n</root>"); err != nil {
		return err
	}
	return nil
}

// characterFilename returns the default character_<ID>_<Level>.xml name.
func characterFilename(c *Character) string {
	level := strings.TrimSpace(c.Level)
	if level == "" {
		level = "0"
	}
	return fmt.Sprintf("character_%s_%s.xml", c.ID, level)
}

const maxFilenameBytes = 255

// Windows reserves these device names regardless of extension.
var reservedFilenames = map[string]struct{}{
	"CON":  {},
	"PRN":  {},
	"AUX":  {},
	"NUL":  {},
	"COM1": {}, "COM2": {}, "COM3": {}, "COM4": {}, "COM5": {},
	"COM6": {}, "COM7": {}, "COM8": {}, "COM9": {},
	"LPT1": {}, "LPT2": {}, "LPT3": {}, "LPT4": {}, "LPT5": {},
	"LPT6": {}, "LPT7": {}, "LPT8": {}, "LPT9": {},
}

// normalizeFilename validates an override, defaults empty input, and appends
// .xml when no extension was supplied.
func normalizeFilename(raw string, c *Character) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return characterFilename(c), nil
	}

	if strings.ContainsRune(name, 0) {
		return "", fmt.Errorf("the file name contains a NUL byte")
	}
	if strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("use a plain file name without path separators")
	}
	if name == "." || name == ".." || filepath.Base(name) != name {
		return "", fmt.Errorf("use a plain file name without folders")
	}
	if strings.HasPrefix(name, ".") {
		return "", fmt.Errorf("do not start a file name with a dot")
	}
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return "", fmt.Errorf("do not end a file name with a dot or space")
	}

	ext := filepath.Ext(name)
	if ext == "" {
		name += ".xml"
	} else if !strings.EqualFold(ext, ".xml") {
		return "", fmt.Errorf("file names must end in .xml")
	}

	stem := strings.TrimSuffix(name, filepath.Ext(name))
	device := strings.SplitN(stem, ".", 2)[0]
	device = strings.TrimRight(strings.ToUpper(device), " .")
	if _, reserved := reservedFilenames[device]; reserved {
		return "", fmt.Errorf("%q is a reserved device name", device)
	}
	if len(name) > maxFilenameBytes {
		return "", fmt.Errorf("file names must be %d bytes or fewer", maxFilenameBytes)
	}

	return name, nil
}

// writeCharacterFile writes one character into dir under name.
func writeCharacterFile(dir, name string, c *Character) error {
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	if err := encodeCharacter(f, c); err != nil {
		return err
	}

	slog.Info("Character extracted successfully", "filename", path)
	return nil
}

// writeCharacter keeps the CLI behavior: CWD + default filename.
func writeCharacter(c *Character) error {
	return writeCharacterFile(".", characterFilename(c), c)
}
