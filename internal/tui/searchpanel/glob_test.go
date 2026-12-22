package searchpanel

import (
	"slices"
	"testing"
)

func TestGlobMatching(t *testing.T) {
	t.Parallel()
	tests := []struct {
		glob, rel string
		want      bool
	}{
		{"", "a.go", true},
		{"", "dir/a.txt", true},
		{"*.go", "a.go", true},
		{"*.go", "dir/b.go", true},
		{"*.go", "dir/a.txt", false},
		{"*.go, *.md", "readme.md", true},
		{"*.go *.md", "readme.md", true},
		{"  *.go ,  *.md  ", "a.go", true},
		{"src/**", "src/a.go", true},
		{"src/**", "src/x/y.go", true},
		{"src/**", "lib/a.go", false},
		{"src/*.go", "src/a.go", true},
		{"src/*.go", "src/x/b.go", false},
		{"**/test_*.go", "test_a.go", true},
		{"**/test_*.go", "pkg/test_a.go", true},
		{"**/test_*.go", "pkg/a_test.go", false},
		{"?oo.go", "foo.go", true},
		{"?oo.go", "fooo.go", false},
		{"*.go", ".go", true},
		{"[ab].go", "a.go", true},
		{"[ab].go", "c.go", false},
		{"[a-c].go", "b.go", true},
		{"[!a].go", "b.go", true},
		{"[!a].go", "a.go", false},
		{"[!a].go", "!.go", true},
		{"日本*.txt", "日本語.txt", true},
		{"日本*.txt", "dir/日本.txt", true},
		{"日本*.txt", "本日.txt", false},
		{"*.{go,md}", "dir/a.md", true},
		{"*.{go,md}", "a.txt", false},
		{"*.{go,md}, *.txt", "a.txt", true},
		{"src/**/*.{go,md}", "src/x/a.go", true},
		{`a\*.go`, "a*.go", true},
		{`a\*.go`, "ab.go", false},
		// "**" inside a segment is a "*": it does not cross a slash.
		{"src/**.go", "src/a.go", true},
		{"src/**.go", "src/a/b.go", false},
	}
	for _, tt := range tests {
		m, err := parseGlob(tt.glob)
		if err != nil {
			t.Fatalf("parseGlob(%q): %v", tt.glob, err)
		}
		if got := m.match(tt.rel); got != tt.want {
			t.Errorf("glob %q on %q = %v, want %v", tt.glob, tt.rel, got, tt.want)
		}
	}
}

func TestGlobInvalidPattern(t *testing.T) {
	t.Parallel()
	for _, glob := range []string{"src/[", "*.{go"} {
		if _, err := parseGlob(glob); err == nil {
			t.Errorf("the invalid glob %q gave no error", glob)
		}
	}
	if m, err := parseGlob(""); err != nil || m != nil {
		t.Fatalf("an empty glob = %v, %v; want the nil matcher", m, err)
	}
}

func TestGlobFilter(t *testing.T) {
	t.Parallel()
	m, err := parseGlob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	got := m.filter([]string{"a.go", "b.txt", "sub/c.go"})
	if len(got) != 2 || got[0] != "a.go" || got[1] != "sub/c.go" {
		t.Fatalf("filter = %v", got)
	}
	if files := (*globMatcher)(nil).filter([]string{"a.txt"}); len(files) != 1 {
		t.Fatalf("the nil matcher filtered: %v", files)
	}
}

func TestGlobPatternsKeepBracesAndEscapesWhole(t *testing.T) {
	t.Parallel()
	got := globPatterns(` *.{go,md}, a\ b.go,,x `)
	if want := []string{"*.{go,md}", `a\ b.go`, "x"}; !slices.Equal(got, want) {
		t.Fatalf("globPatterns = %q, want %q", got, want)
	}
}

func TestGitPathspecsExpandBraces(t *testing.T) {
	t.Parallel()
	tests := []struct {
		glob string
		want []string
	}{
		{"*.go", []string{"*.go"}},
		{"*.{go,md}", []string{"*.go", "*.md"}},
		{"src/{a,b}/*.{go,md}", []string{"src/a/*.go", "src/a/*.md", "src/b/*.go", "src/b/*.md"}},
		{"*.{go,{md,txt}}", []string{"*.go", "*.md", "*.txt"}},
		{"*.{go,}", []string{"*.go", "*."}},
		{`a\{b}.go`, []string{`a\{b}.go`}},
		{"*.go, docs/*.{md,txt}", []string{"*.go", "docs/*.md", "docs/*.txt"}},
	}
	for _, tt := range tests {
		if got := gitPathspecs(tt.glob); !slices.Equal(got, tt.want) {
			t.Errorf("gitPathspecs(%q) = %q, want %q", tt.glob, got, tt.want)
		}
	}
}
