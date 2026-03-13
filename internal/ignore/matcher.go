package ignore

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
)

type Matcher struct {
	ignoredDirs     map[string]struct{}
	ignoredPatterns []string
}

func NewDefaultMatcher() *Matcher {
	return &Matcher{
		ignoredDirs: map[string]struct{}{
			".history":     {},
			".git":         {},
			"node_modules": {},
			"build":        {},
			"dist":         {},
		},
		ignoredPatterns: []string{"*.tmp", "*.swp", "*.cache"},
	}
}

func (m *Matcher) Ignored(path string, isDir bool) bool {
	if m == nil {
		return false
	}

	clean := filepath.Clean(path)
	if clean == "." {
		return false
	}

	parts := strings.Split(filepath.ToSlash(clean), "/")
	for _, part := range parts {
		if _, ok := m.ignoredDirs[part]; ok {
			return true
		}
	}

	if isDir {
		return false
	}

	base := filepath.Base(clean)
	for _, pattern := range m.ignoredPatterns {
		if matched, err := filepath.Match(pattern, base); err == nil && matched {
			return true
		}
	}

	return false
}

func (m *Matcher) GitPathspecExcludes() []string {
	if m == nil {
		return nil
	}

	excludes := make([]string, 0, len(m.ignoredDirs)*4+len(m.ignoredPatterns)*2)
	for name := range m.ignoredDirs {
		excludes = append(excludes,
			":(exclude)"+name,
			":(glob,exclude)"+name+"/**",
			":(glob,exclude)**/"+name,
			":(glob,exclude)**/"+name+"/**",
		)
	}

	for _, pattern := range m.ignoredPatterns {
		excludes = append(excludes,
			":(glob,exclude)"+pattern,
			":(glob,exclude)**/"+pattern,
		)
	}

	return excludes
}

func WalkIncludedPaths(root string, matcher *Matcher) ([]string, error) {
	paths := make([]string, 0)

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}

		if rel == "." {
			return nil
		}

		if matcher != nil && matcher.Ignored(rel, d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if d.IsDir() {
			return nil
		}

		paths = append(paths, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Strings(paths)
	return paths, nil
}
