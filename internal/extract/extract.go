// Package extract decides where selected characters go: it resolves the
// selection, validates destination directories and filenames, applies
// collision suffixes, writes files, and assembles the ZIP download.
package extract

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sdelrio/fg-char-extract/internal/character"
)

var errNoSelection = errors.New("Select at least one character.")

// Target is one character and its validated, final destination. ZIP targets
// carry a Name only.
type Target struct {
	Character *character.Character
	Dir       string
	Name      string
}

// Select resolves the `only`, `all`, or repeated `id` selection in document
// order. `only` wins over `id` and `all`.
func Select(campaign *character.Campaign, ids []string, all bool, only string) ([]*character.Character, error) {
	if only = strings.TrimSpace(only); only != "" {
		selected := campaign.ByID(only)
		if selected == nil {
			return nil, fmt.Errorf("Character %q is not in the loaded campaign.", only)
		}
		return []*character.Character{selected}, nil
	}

	if all {
		if len(campaign.Characters) == 0 {
			return nil, errNoSelection
		}
		characters := make([]*character.Character, len(campaign.Characters))
		for i := range campaign.Characters {
			characters[i] = &campaign.Characters[i]
		}
		return characters, nil
	}

	seen := make(map[string]struct{}, len(ids))
	characters := make([]*character.Character, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		selected := campaign.ByID(id)
		if selected == nil {
			return nil, fmt.Errorf("Character %q is not in the loaded campaign.", id)
		}
		seen[id] = struct{}{}
		characters = append(characters, selected)
	}
	if len(characters) == 0 {
		return nil, errNoSelection
	}
	return characters, nil
}

// ResolveDir resolves a raw directory, defaulting to fallback, and requires an
// existing directory.
func ResolveDir(raw, fallback string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		value = fallback
	}
	if strings.ContainsRune(value, 0) {
		return "", errors.New("The directory path contains a NUL byte.")
	}
	if value == "" {
		return "", errors.New("Choose an output directory.")
	}

	abs, err := filepath.Abs(value)
	if err != nil {
		return "", fmt.Errorf("%q is not a usable directory.", value)
	}
	clean := filepath.Clean(abs)

	info, err := os.Stat(clean)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("%s is not an existing directory.", clean)
	}
	return clean, nil
}

// checkWritableDir probes a directory without leaving a file behind.
func checkWritableDir(dir string) error {
	probe, err := os.CreateTemp(dir, ".fgce-write-*")
	if err != nil {
		return fmt.Errorf("%s is not writable.", dir)
	}
	name := probe.Name()
	if err := probe.Close(); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("%s is not writable.", dir)
	}
	if err := os.Remove(name); err != nil {
		return fmt.Errorf("%s is not writable.", dir)
	}
	return nil
}

// assignUniqueNames applies deterministic, case-insensitive `_1`, `_2`, …
// suffixes per destination directory, in document order.
func assignUniqueNames(targets []Target) {
	used := make(map[string]map[string]struct{}, len(targets))
	for i := range targets {
		names := used[targets[i].Dir]
		if names == nil {
			names = make(map[string]struct{})
			used[targets[i].Dir] = names
		}

		base := targets[i].Name
		candidate := base
		if _, exists := names[strings.ToLower(candidate)]; exists {
			ext := filepath.Ext(base)
			stem := strings.TrimSuffix(base, ext)
			for n := 1; ; n++ {
				candidate = stem + "_" + strconv.Itoa(n) + ext
				if _, exists := names[strings.ToLower(candidate)]; !exists {
					break
				}
			}
		}

		names[strings.ToLower(candidate)] = struct{}{}
		targets[i].Name = candidate
	}
}

// BuildTargets validates every destination directory and filename before
// returning anything that can be written. Empty dir overrides fall back to
// out, empty out falls back to the working directory, and empty filename
// overrides use campaignBase.
func BuildTargets(
	characters []*character.Character, campaignBase, out string,
	files, dirs map[string]string,
) ([]Target, error) {
	workDir, err := os.Getwd()
	if err != nil {
		return nil, errors.New("Could not determine the working directory.")
	}

	targets := make([]Target, len(characters))
	baseDir := ""
	baseResolved := false
	for i := range characters {
		raw := strings.TrimSpace(dirs[characters[i].ID])
		if raw == "" {
			if !baseResolved {
				baseDir, err = ResolveDir(out, workDir)
				if err != nil {
					return nil, err
				}
				baseResolved = true
			}
			targets[i] = Target{Character: characters[i], Dir: baseDir}
			continue
		}

		dir, err := ResolveDir(raw, workDir)
		if err != nil {
			return nil, err
		}
		targets[i] = Target{Character: characters[i], Dir: dir}
	}

	validated := make(map[string]struct{}, len(targets))
	for _, target := range targets {
		if _, ok := validated[target.Dir]; ok {
			continue
		}
		if err := checkWritableDir(target.Dir); err != nil {
			return nil, err
		}
		validated[target.Dir] = struct{}{}
	}

	for i := range targets {
		name, err := character.NormalizeFilename(
			files[targets[i].Character.ID], campaignBase, targets[i].Character)
		if err != nil {
			return nil, fmt.Errorf("filename for %s: %w", targets[i].Character.ID, err)
		}
		targets[i].Name = name
	}
	assignUniqueNames(targets)

	return targets, nil
}

// BuildDownloadTargets resolves ZIP entry names in one namespace. Empty
// filename overrides use campaignBase.
func BuildDownloadTargets(
	characters []*character.Character, campaignBase string, files map[string]string,
) ([]Target, error) {
	targets := make([]Target, len(characters))
	for i := range characters {
		name, err := character.NormalizeFilename(
			files[characters[i].ID], campaignBase, characters[i])
		if err != nil {
			return nil, fmt.Errorf("filename for %s: %w", characters[i].ID, err)
		}
		targets[i] = Target{Character: characters[i], Name: name}
	}
	assignUniqueNames(targets)
	return targets, nil
}

// Write encodes every document before writing the first file, so an encoder
// error cannot leave a half-written batch.
func Write(targets []Target) error {
	type file struct {
		dir  string
		name string
		data []byte
	}

	encoded := make([]file, len(targets))
	for i := range targets {
		var buf bytes.Buffer
		if err := character.Encode(&buf, targets[i].Character); err != nil {
			return fmt.Errorf("encoding %s: %w", targets[i].Character.ID, err)
		}
		encoded[i] = file{dir: targets[i].Dir, name: targets[i].Name, data: buf.Bytes()}
	}

	for _, output := range encoded {
		root, err := os.OpenRoot(output.dir)
		if err != nil {
			return fmt.Errorf("opening %s: %w", output.dir, err)
		}
		err = root.WriteFile(output.name, output.data, 0o600)
		closeErr := root.Close()
		if err != nil {
			return fmt.Errorf("writing %s: %w",
				filepath.Join(output.dir, output.name), err)
		}
		if closeErr != nil {
			return fmt.Errorf("closing %s: %w", output.dir, closeErr)
		}
	}
	return nil
}

// Zip assembles the download archive in memory.
func Zip(targets []Target) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, target := range targets {
		writer, err := zw.Create(target.Name)
		if err != nil {
			return nil, fmt.Errorf("creating ZIP entry %s: %w", target.Name, err)
		}
		if err := character.Encode(writer, target.Character); err != nil {
			return nil, fmt.Errorf("encoding %s: %w", target.Character.ID, err)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("closing ZIP: %w", err)
	}
	return buf.Bytes(), nil
}

// Paths returns the destination path of every target, for logging.
func Paths(targets []Target) []string {
	paths := make([]string, len(targets))
	for i := range targets {
		paths[i] = filepath.Join(targets[i].Dir, targets[i].Name)
	}
	return paths
}
