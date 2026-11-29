package plugin

import (
	"context"
	"slices"
	"testing"

	lua "github.com/yuin/gopher-lua"

	"github.com/tbxark/gvim/pluginapi"
)

func TestTaskWaitCancellationUnlinksWaiter(t *testing.T) {
	for _, timeout := range []lua.LValue{lua.LNil, lua.LNumber(60000)} {
		t.Run(timeout.String(), func(t *testing.T) {
			r := New(Options{})
			p := &plugin{r: r, pctx: context.Background()}
			target := &task{p: p}
			handle := &lua.LUserData{Value: &object{kind: kindTask, value: target}}
			park := func() *task {
				t.Helper()
				waiter := &task{p: p}
				c := &awaitCall{r: r, p: p, t: waiter, args: []lua.LValue{handle, timeout}}
				awaitTaskWait(c)
				if c.park == nil {
					t.Fatalf("wait did not park: %v, %s", c.err, c.raise)
				}
				if err := r.park(waiter, c.park, true); err != nil {
					t.Fatal(err)
				}
				return waiter
			}
			first, canceled, last := park(), park(), park()
			r.cancelTask(canceled)
			want := []pluginapi.Token{first.waiting, last.waiting}
			if !slices.Equal(target.waiters, want) {
				t.Fatalf("waiters after cancellation = %v, want %v", target.waiters, want)
			}
			for range 100 {
				r.cancelTask(park())
			}
			if !slices.Equal(target.waiters, want) {
				t.Fatalf("repeated cancellations retained %d waiters, want 2", len(target.waiters))
			}
			r.finishTask(target, []lua.LValue{lua.LString("done")})
			if len(r.inbox) != 2 || r.inbox[0].Token != want[0] || r.inbox[1].Token != want[1] {
				t.Fatalf("settlement woke canceled or missing waiters: %+v", r.inbox)
			}
			r.cancelTask(first)
			r.cancelTask(last)
			if len(r.waits) != 0 {
				t.Fatalf("waits after cleanup = %d, want 0", len(r.waits))
			}
		})
	}
}
