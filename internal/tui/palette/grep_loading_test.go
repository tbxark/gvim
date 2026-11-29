package palette

import "testing"

// indexedGrepper only returns hits for files the request actually searched.
type indexedGrepper struct{}

func (indexedGrepper) Search(req GrepRequest) ([]GrepHit, error) {
	var hits []GrepHit
	for _, path := range req.Files {
		hits = append(hits, GrepHit{Rel: path, Line: 1, Col: 1, Text: req.Text})
	}
	return hits, nil
}

func TestLiveGrepRefreshesLoadingFileIndex(t *testing.T) {
	t.Parallel()
	for _, partial := range []bool{false, true} {
		t.Run(map[bool]string{false: "empty", true: "partial"}[partial], func(t *testing.T) {
			files := &fakeFiles{loading: true}
			if partial {
				files.files = []string{"a.go"}
			}
			p := New(Options{Live: true, Query: "needle", Files: files, Grep: indexedGrepper{}})
			initial := p.Init()
			if initial == nil {
				t.Fatal("missing initial search")
			}
			poll := p.update(initial())
			if poll == nil {
				t.Fatal("search of a loading index scheduled no refresh")
			}
			if p.grep.done {
				t.Fatal("loading index was presented as a completed search")
			}
			tick := poll().(fileTickMsg)
			foreign := tick
			foreign.Owner.Generation++
			if p.update(foreign) != nil {
				t.Fatal("foreign workspace tick started a search")
			}
			old := tick
			old.Token++
			if p.update(old) != nil {
				t.Fatal("another palette's tick started a search")
			}
			files.files, files.loading = []string{"a.go", "b.go"}, false
			search := p.update(tick)
			if search == nil {
				t.Fatal("index tick did not rerun live grep")
			}
			if p.update(tick) != nil {
				t.Fatal("duplicate loading tick forked the search")
			}
			if follow := p.update(search()); follow != nil {
				t.Fatal("completed index kept polling")
			}
			if len(p.grep.hits) != 2 || p.grep.hits[1].Rel != "b.go" {
				t.Fatalf("completed index hits = %+v, want both files", p.grep.hits)
			}
			p.open = false
			if p.update(tick) != nil {
				t.Fatal("closed palette accepted a loading tick")
			}
		})
	}
}

func TestLiveGrepIndexPollStopsForNewQueryOrScopes(t *testing.T) {
	t.Parallel()
	for _, change := range []string{"query", "scope", "cancel"} {
		t.Run(change, func(t *testing.T) {
			p := New(Options{Live: true, Query: "needle", Files: &fakeFiles{loading: true}, Grep: indexedGrepper{}})
			initial := p.Init()()
			poll := p.update(initial)
			if poll == nil {
				t.Fatal("loading index did not schedule refresh")
			}
			tick := poll()
			switch change {
			case "query":
				p.update(typed("x"))
			case "scope":
				cmd := p.update(altKey('l'))
				if cmd == nil {
					t.Fatal("disabling files did not rerun search")
				}
				if p.update(cmd()) != nil {
					t.Fatal("file-free search kept polling the index")
				}
			case "cancel":
				p.CancelWork()
			}
			if p.update(initial) != nil || p.update(tick) != nil {
				t.Fatal("stale result/tick restarted an obsolete search")
			}
		})
	}
}
