package character

import (
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Encode writes the standalone document for one character.
func Encode(w io.Writer, c *Character) error {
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
					total := skillTotal(abilityBonus, currentSkillProf, c.ProfBonus)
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
						if value, ok := parseInt(string(token)); ok {
							currentSkillProf = value
						}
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

// defaultCampaignBase is the filename prefix used when the campaign path has
// no usable stem, for example a file literally named ".xml".
const defaultCampaignBase = "character"

// Filename returns the default <campaign>_<ID>_<Level>.xml name. A blank
// campaign base falls back to "character".
func Filename(campaignBase string, c *Character) string {
	base := strings.TrimSpace(campaignBase)
	if base == "" {
		base = defaultCampaignBase
	}
	level := strings.TrimSpace(c.Level)
	if level == "" {
		level = "0"
	}
	return fmt.Sprintf("%s_%s_%s.xml", base, c.ID, level)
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
func NormalizeFilename(raw, campaignBase string, c *Character) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return Filename(campaignBase, c), nil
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

// FilenameFromPattern expands the constrained bulk-rename tokens {campaign},
// {id}, {level}, and {name} for one character, appends .xml, and validates the
// result with NormalizeFilename. Patterns cannot contain path separators or an
// extension, and token values are sanitized so they can never create a folder.
func FilenameFromPattern(pattern, campaignBase string, c *Character) (string, error) {
	trimmed := strings.TrimSpace(pattern)
	if trimmed == "" {
		return "", fmt.Errorf("enter a filename pattern")
	}
	if strings.ContainsRune(trimmed, 0) {
		return "", fmt.Errorf("the pattern contains a NUL byte")
	}
	if strings.ContainsAny(trimmed, `/\`) {
		return "", fmt.Errorf("patterns cannot contain path separators")
	}
	if strings.Contains(strings.ToLower(trimmed), ".xml") {
		return "", fmt.Errorf("do not include .xml; the extension is added automatically")
	}

	name := strings.TrimSpace(c.Name)
	if name == "" {
		name = c.ID
	}
	level := strings.TrimSpace(c.Level)
	if level == "" {
		level = "0"
	}
	values := map[string]string{
		"campaign": sanitizeToken(campaignBase),
		"id":       sanitizeToken(c.ID),
		"level":    sanitizeToken(level),
		"name":     sanitizeToken(name),
	}
	if values["campaign"] == "" {
		values["campaign"] = defaultCampaignBase
	}

	var expanded strings.Builder
	for i := 0; i < len(trimmed); {
		switch trimmed[i] {
		case '{':
			end := strings.IndexByte(trimmed[i+1:], '}')
			if end < 0 {
				return "", fmt.Errorf("close the %s token", trimmed[i:])
			}
			token := trimmed[i+1 : i+1+end]
			value, ok := values[token]
			if !ok {
				return "", fmt.Errorf("unknown pattern token {%s}", token)
			}
			expanded.WriteString(value)
			i += end + 2
		case '}':
			return "", fmt.Errorf("unexpected } in the pattern")
		default:
			expanded.WriteByte(trimmed[i])
			i++
		}
	}

	return NormalizeFilename(expanded.String()+".xml", campaignBase, c)
}

// sanitizeToken trims one token value and replaces path separators and control
// characters so a value can never escape the output directory.
func sanitizeToken(value string) string {
	var cleaned strings.Builder
	for _, r := range strings.TrimSpace(value) {
		if r == '/' || r == '\\' || r == 0 || r < 0x20 || r == 0x7f {
			cleaned.WriteByte('-')
			continue
		}
		cleaned.WriteRune(r)
	}
	return cleaned.String()
}

// WriteFile writes one character into dir under name.
func WriteFile(dir, name string, c *Character) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("opening output directory %s: %w", dir, err)
	}
	defer root.Close()

	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("creating %s: %w", name, err)
	}
	defer f.Close()

	if err := Encode(f, c); err != nil {
		return fmt.Errorf("encoding %s: %w", name, err)
	}

	return nil
}

// WriteToWorkingDir keeps the CLI behavior: CWD + default filename.
func WriteToWorkingDir(campaignBase string, c *Character) error {
	return WriteFile(".", Filename(campaignBase, c), c)
}
