package search

import (
	"strings"
	"testing"

	"github.com/tbxark/gvim/buffer"
)

func BenchmarkCompileQueryFindStringMiss(b *testing.B) {
	text := strings.Repeat("func renderFrame(ctx Context, width int) error {\n\treturn nil\n}\n", 200)
	cq, err := CompileQuery(Query{Text: "definitelyNotInFile", CaseSensitive: true})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if got := cq.FindString(text); len(got) != 0 {
			b.Fatalf("got %d matches", len(got))
		}
	}
}

func BenchmarkCompileQueryFindStringHit(b *testing.B) {
	text := strings.Repeat("func renderFrame(ctx Context, width int) error {\n\treturn nil\n}\n", 200)
	cq, err := CompileQuery(Query{Text: "renderFrame", CaseSensitive: true})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if got := cq.FindString(text); len(got) == 0 {
			b.Fatal("expected matches")
		}
	}
}

func BenchmarkCompileQueryFindStringLimit(b *testing.B) {
	text := strings.Repeat("func renderFrame(ctx Context, width int) error {\n\treturn nil\n}\n", 200)
	cq, err := CompileQuery(Query{Text: "renderFrame", CaseSensitive: true})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if got := cq.FindStringLimit(text, 10); len(got) != 10 {
			b.Fatalf("got %d matches, want 10", len(got))
		}
	}
}

func BenchmarkFindLiteral(b *testing.B) {
	buf := buffer.New(strings.Repeat("func renderFrame() { return }\n", 10000))
	q := Query{Text: "renderFrame", CaseSensitive: true}
	b.ReportAllocs()
	for b.Loop() {
		if got, err := Find(buf, q); err != nil || len(got) != 10000 {
			b.Fatalf("Find = %d matches, %v", len(got), err)
		}
	}
}

func BenchmarkFindNextDense(b *testing.B) {
	s := buffer.New(strings.Repeat("a", 1<<18)).Snapshot()
	defer s.Release()
	q := Query{Text: "a", CaseSensitive: true}
	b.ReportAllocs()
	for b.Loop() {
		got, found, _, _, err := FindNextAt(s, q, buffer.Pos{}, Forward, 0, Cursor{})
		if err != nil || !found || got != m(0, 0, 0, 1) {
			b.Fatalf("FindNextAt = %v, %v, %v", got, found, err)
		}
	}
}

func BenchmarkPlanReplaceRegex(b *testing.B) {
	buf := buffer.New(strings.Repeat("key=42\n", 10000))
	q := Query{Text: "key=([0-9]+)", Regex: true, CaseSensitive: true}
	b.ReportAllocs()
	for b.Loop() {
		if got, err := PlanReplace(buf, q, "$1px"); err != nil || len(got) != 10000 || got[9999].Text != "42px" {
			b.Fatalf("PlanReplace = %d edits, %v", len(got), err)
		}
	}
}
