package config

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// DiscoveredProject represents a project detected from files in the workspace.
type DiscoveredProject struct {
	Name       string
	Path       string
	Language   string
	DetectFile string
	BuildCmd   string
	TestCmd    string
	IsAndroid  bool
}

// DetectProjectType reports whether a directory contains a recognized project file.
func DetectProjectType(path string) bool {
	_, _, ok := detectProjectLanguage(path)
	return ok
}

func detectProjectLanguage(path string) (string, string, bool) {
	if fileExists(filepath.Join(path, "go.mod")) {
		return "go", "go.mod", true
	}
	if fileExists(filepath.Join(path, "Cargo.toml")) {
		return "rust", "Cargo.toml", true
	}
	if fileExists(filepath.Join(path, "build.gradle.kts")) {
		return "kotlin", "build.gradle.kts", true
	}
	if fileExists(filepath.Join(path, "build.gradle")) {
		return "kotlin", "build.gradle", true
	}
	if fileExists(filepath.Join(path, "package.json")) {
		return "node", "package.json", true
	}
	if fileExists(filepath.Join(path, "pom.xml")) {
		return "maven", "pom.xml", true
	}
	if fileExists(filepath.Join(path, "Makefile")) {
		return "make", "Makefile", true
	}
	return "", "", false
}

// ScanProjects recursively scans a workspace root and returns detected projects.
func ScanProjects(root string) ([]DiscoveredProject, error) {
	if root == "" {
		root = "."
	}

	absRoot, err := filepath.Abs(root)
	if err == nil {
		root = absRoot
	}

	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%q is not a directory", root)
	}

	projects := []DiscoveredProject{}
	seen := map[string]struct{}{}
	projectLanguages := map[string]string{}

	if err := filepath.WalkDir(root, func(current string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d == nil || !d.IsDir() {
			return nil
		}
		if shouldSkipDir(d.Name()) {
			return filepath.SkipDir
		}

		lang, detectFile, ok := detectProjectLanguage(current)
		if !ok {
			return nil
		}

		key := filepath.Clean(current)
		if _, exists := seen[key]; exists {
			return nil
		}
		seen[key] = struct{}{}

		// Skip nested projects that are submodules of a same-language
		// parent project (e.g. Gradle `app/` module inside a Kotlin root).
		if parentLang, ok := projectLanguages[filepath.Dir(current)]; ok && parentLang == lang {
			return filepath.SkipDir
		}

		buildCmd, testCmd := DefaultCommands(lang)
		projects = append(projects, DiscoveredProject{
			Name:       filepath.Base(current),
			Path:       current,
			Language:   lang,
			DetectFile: detectFile,
			BuildCmd:   buildCmd,
			TestCmd:    testCmd,
			IsAndroid:  IsAndroidProject(current),
		})
		projectLanguages[current] = lang
		return nil
	}); err != nil {
		return nil, err
	}

	return projects, nil
}

func shouldSkipDir(name string) bool {
	if name == "." || name == ".." {
		return false
	}
	switch name {
	case ".git", ".hg", ".svn":
		return true
	case ".gobuild", ".idea", ".vscode", "node_modules", "vendor", "dist", "build", "bin", "target", "coverage":
		return true
	default:
		if len(name) > 0 && name[0] == '.' {
			return true
		}
		return false
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// IsAndroidProject reports whether a Gradle project uses the Android plugin.
func IsAndroidProject(path string) bool {
	for _, name := range []string{"build.gradle", "build.gradle.kts"} {
		content, err := os.ReadFile(filepath.Join(path, name))
		if err != nil {
			continue
		}
		text := string(content)
		if strings.Contains(text, "com.android.application") ||
			strings.Contains(text, "com.android.library") ||
			strings.Contains(text, "com.android") {
			return true
		}
	}
	// Fallback: AndroidManifest.xml present.
	if fileExists(filepath.Join(path, "src", "main", "AndroidManifest.xml")) {
		return true
	}
	return false
}

// FindLatestApk returns the most recently modified APK under root's build outputs.
func FindLatestApk(root string) string {
	var latest string
	var latestTime int64
	filepath.WalkDir(root, func(current string, d fs.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".apk") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if info.ModTime().UnixNano() > latestTime {
			latestTime = info.ModTime().UnixNano()
			latest = current
		}
		return nil
	})
	return latest
}

// DefaultCommands returns the default build and test commands for a language.
func DefaultCommands(language string) (string, string) {
	switch language {
	case "go":
		return "go build ./...", "go test -v ./..."
	case "rust":
		return "cargo build", "cargo test"
	case "node":
		return "npm run build", "npm test"
	case "kotlin":
		return "./gradlew build", "./gradlew test"
	case "maven", "java":
		return "mvn compile", "mvn test"
	case "make":
		return "make", "make test"
	default:
		return "", ""
	}
}
