// Package schema reads the settings schema from the installed Claude Code, so
// that the editor always matches the version that reads the settings.
package schema

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrNotFound   = errors.New("could not find Claude Code on this computer")
	errNoSettings = errors.New("Claude Code did not print a settings schema")
)

// OutdatedError means that Claude Code is older than its --settings-schema flag.
type OutdatedError struct{ Version string }

func (e *OutdatedError) Error() string {
	return fmt.Sprintf("Claude Code %s is too old to list its settings", e.Version)
}

type Result struct {
	Version string          `json:"version"`
	Binary  string          `json:"binary"`
	Schema  json.RawMessage `json:"schema"`
}

type Loader struct {
	mu      sync.Mutex
	results map[string]Result
}

func NewLoader() *Loader {
	return &Loader{results: map[string]Result{}}
}

// Load returns the schema of the installed Claude Code. It runs the executable
// again only after it changes, for example after an update.
func (l *Loader) Load() (Result, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	var errs []error
	for _, binary := range candidates() {
		result, err := l.loadFrom(binary)
		if err == nil {
			return result, nil
		}
		errs = append(errs, fmt.Errorf("%s: %w", binary, err))
	}
	if len(errs) == 0 {
		return Result{}, ErrNotFound
	}
	return Result{}, errors.Join(errs...)
}

func (l *Loader) loadFrom(binary string) (Result, error) {
	info, err := os.Stat(binary)
	if err != nil {
		return Result{}, err
	}
	key := fmt.Sprintf("%s|%d|%d", binary, info.Size(), info.ModTime().UnixNano())
	if result, ok := l.results[key]; ok {
		return result, nil
	}

	text, err := run(binary, "--settings-schema")
	var exit *exec.ExitError
	if errors.As(err, &exit) && bytes.Contains(exit.Stderr, []byte("unknown option")) {
		return Result{}, &OutdatedError{Version: version(binary)}
	}
	if err != nil {
		return Result{}, err
	}
	var check struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if json.Unmarshal(text, &check) != nil || len(check.Properties) == 0 {
		return Result{}, errNoSettings
	}

	result := Result{Version: version(binary), Binary: binary, Schema: text}
	l.results[key] = result
	return result, nil
}

// version reads "2.1.348" from "2.1.348 (Claude Code)".
func version(binary string) string {
	out, _ := run(binary, "--version")
	number, _, _ := strings.Cut(strings.TrimSpace(string(out)), " ")
	return number
}

func run(binary, flag string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, binary, flag).Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			err = fmt.Errorf("%w: %s", err, bytes.TrimSpace(exit.Stderr))
		}
		return nil, fmt.Errorf("%s: %w", flag, err)
	}
	return out, nil
}

// Executables lists the Claude Code executables on this computer, most likely first.
func Executables() []string {
	return candidates()
}

// candidates lists Claude Code executables, most likely first. Apps started from
// the Dock or Start menu often have a short PATH, so common install folders are
// checked too.
func candidates() []string {
	name := "claude"
	if runtime.GOOS == "windows" {
		name = "claude.exe"
	}
	var paths []string
	if p, err := exec.LookPath(name); err == nil {
		paths = append(paths, p)
	}
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths,
			filepath.Join(home, ".local", "bin", name),
			filepath.Join(home, ".claude", "local", name),
		)
		paths = append(paths, newestVersion(filepath.Join(home, ".local", "share", "claude", "versions"))...)
	}
	if runtime.GOOS != "windows" {
		paths = append(paths, "/opt/homebrew/bin/claude", "/usr/local/bin/claude")
	}

	var found []string
	for _, p := range paths {
		resolved, err := filepath.EvalSymlinks(p)
		if err != nil {
			continue
		}
		if info, err := os.Stat(resolved); err != nil || info.IsDir() || slices.Contains(found, resolved) {
			continue
		}
		found = append(found, resolved)
	}
	return found
}

// newestVersion returns the newest executable in the native installer's versions folder.
func newestVersion(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	if len(names) == 0 {
		return nil
	}
	slices.SortFunc(names, compareVersions)
	return []string{filepath.Join(dir, names[len(names)-1])}
}

func compareVersions(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(pa), len(pb)) {
		var na, nb int
		if i < len(pa) {
			na, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			nb, _ = strconv.Atoi(pb[i])
		}
		if c := cmp.Compare(na, nb); c != 0 {
			return c
		}
	}
	return strings.Compare(a, b)
}
