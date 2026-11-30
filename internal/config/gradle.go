package config

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var includeRe = regexp.MustCompile(`include\s*\(?["']([^"']+)["']`)

// GradleModules discovers submodules of a Gradle project rooted at root.
// It parses settings.gradle(.kts) include statements and falls back to
// scanning immediate subdirectories containing a build.gradle(.kts).
func GradleModules(root string) ([]string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		absRoot = root
	}

	modules := map[string]struct{}{}

	// Parse settings files.
	for _, name := range []string{"settings.gradle", "settings.gradle.kts"} {
		f, err := os.Open(filepath.Join(absRoot, name))
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			for _, m := range includeRe.FindAllStringSubmatch(line, -1) {
				mod := normalizeModule(m[1])
				if mod != "" {
					modules[mod] = struct{}{}
				}
			}
		}
		f.Close()
	}

	// Fallback: scan immediate subdirectories.
	if len(modules) == 0 {
		entries, err := os.ReadDir(absRoot)
		if err == nil {
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				if _, err := os.Stat(filepath.Join(absRoot, e.Name(), "build.gradle")); err == nil {
					modules[":"+e.Name()] = struct{}{}
					continue
				}
				if _, err := os.Stat(filepath.Join(absRoot, e.Name(), "build.gradle.kts")); err == nil {
					modules[":"+e.Name()] = struct{}{}
				}
			}
		}
	}

	out := make([]string, 0, len(modules))
	for m := range modules {
		out = append(out, m)
	}
	sort.Strings(out)
	return out, nil
}

// normalizeModule converts an include argument like ":app" or "app" or
// ":core:utils" into a colon-prefixed Gradle module path.
func normalizeModule(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// Handle comma-separated? includeRe captures one at a time.
	s = strings.Trim(s, "\"'")
	if s == "" {
		return ""
	}
	if !strings.HasPrefix(s, ":") {
		s = ":" + s
	}
	// Remove trailing slashes just in case.
	s = strings.TrimRight(s, "/")
	return s
}