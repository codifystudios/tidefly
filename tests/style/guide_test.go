package style_test

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const (
	rootDir        = "../.."
	packagePrefix  = "github.com/codifystudios/tidefly/"
	maxFileLines   = 500
	maxFolderFiles = 8
)

var generated = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)

// allowedPlatformImports are the only internal/plane packages that code under
// internal/plane/platform may depend on. Everything else is a feature or a
// higher layer.
var allowedPlatformImports = []string{
	"internal/plane/platform/",
	"internal/plane/models",
	"internal/plane/infra/runtime",
}

type goFile struct {
	rel       string
	lines     int
	generated bool
}

func collectGoFiles(t *testing.T) []goFile {
	t.Helper()
	var files []goFile
	err := filepath.WalkDir(rootDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path != rootDir && (name == ".git" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") {
			return nil
		}
		rel, err := filepath.Rel(rootDir, path)
		if err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		gen := false
		lines := 0
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			line := sc.Text()
			lines++
			if !gen && generated.MatchString(strings.TrimSpace(line)) {
				gen = true
			}
		}
		scanErr := sc.Err()
		closeErr := f.Close()
		if scanErr != nil {
			return scanErr
		}
		if closeErr != nil {
			return closeErr
		}
		files = append(files, goFile{rel: filepath.ToSlash(rel), lines: lines, generated: gen})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].rel < files[j].rel })
	return files
}

func readBaseline(t *testing.T) map[string]int {
	t.Helper()
	path := filepath.Join(rootDir, "tests", "style", "baseline.txt")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	baseline := make(map[string]int)
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 || (fields[0] != "file" && fields[0] != "folder") {
			t.Fatalf("baseline %s: expected \"file|folder PATH NUMBER\", got %q", path, line)
		}
		n, err := strconv.Atoi(fields[2])
		if err != nil || n <= 0 {
			t.Fatalf("baseline %s: invalid number in %q", path, line)
		}
		key := fields[0] + " " + fields[1]
		if _, exists := baseline[key]; exists {
			t.Fatalf("baseline %s: duplicate key %q", path, key)
		}
		baseline[key] = n
	}
	return baseline
}

func TestSizeLimits(t *testing.T) {
	baseline := readBaseline(t)
	files := collectGoFiles(t)

	folders := make(map[string]int)
	var problems []string
	for _, f := range files {
		if f.generated {
			continue
		}
		limit := maxFileLines
		if recorded, ok := baseline["file "+f.rel]; ok {
			limit = recorded
		}
		if f.lines > limit {
			problems = append(problems, "file "+f.rel+": "+strconv.Itoa(f.lines)+" lines (max "+strconv.Itoa(limit)+")")
		}
		folder := filepath.ToSlash(filepath.Dir(f.rel))
		if folder != "." && !strings.HasSuffix(f.rel, "_test.go") {
			folders[folder]++
		}
	}
	for folder, count := range folders {
		limit := maxFolderFiles
		if recorded, ok := baseline["folder "+folder]; ok {
			limit = recorded
		}
		if count > limit {
			problems = append(problems, "folder "+folder+": "+strconv.Itoa(count)+" non-test Go files (max "+strconv.Itoa(limit)+")")
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p)
	}
	if len(problems) > 0 {
		t.Log("Existing violations are pinned in tests/style/baseline.txt; only growth beyond the recorded number fails.")
	}
}

func TestPlatformImportDirection(t *testing.T) {
	prefix := "internal/plane/platform/"
	importRe := regexp.MustCompile(`^\s*(?:import\s+)?(?:[A-Za-z_][A-Za-z0-9_]*\s+)?"([^"]+)"`)
	for _, f := range collectGoFiles(t) {
		if f.generated || !strings.HasPrefix(f.rel, prefix) {
			continue
		}
		path := filepath.Join(rootDir, f.rel)
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(file)
		lineno := 0
		for sc.Scan() {
			lineno++
			m := importRe.FindStringSubmatch(sc.Text())
			if m == nil || !strings.HasPrefix(m[1], packagePrefix) {
				continue
			}
			target := strings.TrimPrefix(m[1], packagePrefix)
			allowed := false
			for _, ok := range allowedPlatformImports {
				if strings.HasPrefix(target, ok) {
					allowed = true
					break
				}
			}
			if !allowed {
				t.Errorf("%s:%d: platform must not import %s", f.rel, lineno, target)
			}
		}
		if err := sc.Err(); err != nil {
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
