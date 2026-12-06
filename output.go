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
