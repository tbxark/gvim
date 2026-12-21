package editor

import (
	"context"
	"fmt"
	"github.com/tbxark/gvim/document"
)

// SavePlan is an explicit save prepared on the editor's goroutine: Save, Save As or
// Save All. PlanSave, PlanSaveAs and PlanSaveAll build it and change no file. Run
// writes its files and reads only the plan, so it may run in a command. ApplySavePlan
// records the results on the editor's goroutine. Save, Save As and Save All are each a
// plan, a run and an apply in one call, so the synchronous and the asynchronous saves
// write the same way.
type SavePlan struct {
	jobs     []document.SaveJob
	all      bool   // Save All: the status is the summary of the tabs
	untitled int    // Save All: modified tabs with no file name, skipped
	readOnly int    // Save All: modified read-only tabs, skipped
	renameTo string // Save As: the path the document takes once it is written
	// reservation is the Save As target claim acquired on the editor's goroutine before
	// the write command starts; ApplySavePlan releases it on every outcome. A plan that
	// is dropped without applying must call Release.
	reservation *sharedSaveReservation
}

// Release drops the plan's snapshots and Save As reservation. ApplySavePlan
// calls it after Run. Call it directly when abandoning a plan before Run.
func (p SavePlan) Release() {
	for _, j := range p.jobs {
		if lg := j.LargeSave(); lg != nil {
			lg.Snap.Release()
		}
	}
	if p.reservation != nil {
		p.reservation.Release()
	}
}

// Run writes the planned files one after another and returns their results. It reads
// only the plan, so it may run in a command.
func (p SavePlan) Run() []document.SaveResult {
	return p.RunContext(context.Background())
}

// RunContext is Run for a caller that may stop the writes. A large document that is
// being written stops at the next step of about 1 MiB when ctx is cancelled, removes
// its temporary file and reports the context's error. The files after it are not
// written, and carry the same error.
func (p SavePlan) RunContext(ctx context.Context) []document.SaveResult {
	results := make([]document.SaveResult, len(p.jobs))
	for i, j := range p.jobs {
		results[i] = j.RunContext(ctx)
	}
	return results
}

// PlanSave prepares the save of the active document, as Save does, and changes no
// file. A missing tab, a read-only document and an untitled one are refused with
// their errors, which are also the tab's status. The save-time options are applied to
// the buffer here.
func (e *Editor) PlanSave() (SavePlan, error) {
	d := e.Active()
	if d == nil {
		err := ErrNoDocument
		e.setError(err)
		return SavePlan{}, err
	}
	if d.Ext().Virtual {
		e.setError(document.ErrVirtual)
		return SavePlan{}, document.ErrVirtual
	}
	// A large document whose file changed under it is read-only, but the reason is the
	// change, not a setting.
	_ = d.CheckSource()
	if d.Frozen() {
		e.setError(document.ErrFileChanged)
		return SavePlan{}, document.ErrFileChanged
	}
	if d.ReadOnly() {
		err := document.ErrReadOnly
		e.setError(err)
		return SavePlan{}, err
	}
	if d.Untitled() {
		err := document.ErrNoPath
		e.setError(err)
		return SavePlan{}, err
	}
	return SavePlan{jobs: []document.SaveJob{d.PlanSave(d.Path, e.opts.saveOptions())}}, nil
}

// PlanSaveAs prepares the write of the active document to path, as SaveAs does, and
// changes no file. It refuses a path that another tab has open, and an empty path. An
// existing file other than the document's own is refused when the write runs, unless
// force is set. The document takes path once the write works (see ApplySavePlan). When the
// editor has a cross-workspace registry, PlanSaveAs also takes a revocable reservation on
// the target (SharedBuffers.ReserveSaveAs): other workspaces cannot open, register or
// Save As onto it until this plan applies or is released, so the ownership check cannot
// be beaten by the asynchronous write that follows.
func (e *Editor) PlanSaveAs(path string, force bool) (SavePlan, error) {
	d := e.Active()
	if d == nil {
		err := fmt.Errorf("save as: %w", ErrNoDocument)
		e.setError(err)
		return SavePlan{}, err
	}
	if d.Ext().Virtual {
		e.setError(document.ErrVirtual)
		return SavePlan{}, document.ErrVirtual
	}
	path, err := e.openPath(path)
	if err != nil {
		e.setError(err)
		return SavePlan{}, err
	}
	if i := e.openElsewhere(path, e.active); i >= 0 {
		err := fmt.Errorf("save as %s: %w", path, document.ErrAlreadyOpen)
		e.setError(err)
		return SavePlan{}, err
	}
	if path == "" {
		err := fmt.Errorf("save as: %w", document.ErrEmptyPath)
		e.setError(err)
		return SavePlan{}, err
	}
	var reservation *sharedSaveReservation
	if e.shared != nil {
		var rerr error
		reservation, rerr = e.shared.ReserveSaveAs(e, d, path)
		if rerr != nil {
			e.setError(rerr)
			return SavePlan{}, rerr
		}
	}
	job := d.PlanSave(path, e.opts.saveOptions())
	job.CheckDisk = false
	job.RefuseExisting = !force
	job.OwnPath = d.Path
	return SavePlan{jobs: []document.SaveJob{job}, renameTo: path, reservation: reservation}, nil
}

// PlanSaveAll prepares the save of every modified tab, as save_all does, and changes
// no file. A modified tab with no file name, or a read-only one, gets no job. It is
// counted instead, for the summary.
func (e *Editor) PlanSaveAll() (SavePlan, error) {
	if e.Active() == nil {
		err := ErrNoDocument
		e.setError(err)
		return SavePlan{}, err
	}
	p := SavePlan{all: true}
	for _, d := range e.docs {
		if !d.Dirty() {
			continue
		}
		switch {
		case d.ReadOnly():
			p.readOnly++
		case d.Untitled():
			p.untitled++
		default:
			p.jobs = append(p.jobs, d.PlanSave(d.Path, e.opts.saveOptions()))
		}
	}
	return p, nil
}

// ApplySavePlan records the results of a planned save on the editor's goroutine. A
// written file marks its document saved (see ApplySaves), and a Save As then takes
// its path and becomes a permanent tab, unless its tab was closed during the write.
// The document that was saved gets the status "Saved", or the failure. Save All sets
// the active tab's status to its summary. It returns the failure, or nil when every
// write worked.
func (e *Editor) ApplySavePlan(p SavePlan, results []document.SaveResult) error {
	// Release the Save As target claim on every outcome, including an error or a
	// cancelled write; the writes have finished by the time this applies.
	defer p.Release()
	err := e.ApplySaves(results)
	if p.all {
		for _, r := range results {
			// The summary replaces the note of a large document's save.
			_ = r.Job.Doc.SavedStatus()
		}
		return e.saveAllStatus(results, p)
	}
	if len(results) == 0 || err != nil {
		return err
	}
	d := results[0].Job.Doc
	if e.indexOfDoc(d) < 0 {
		// The tab was closed while the file was written: the write is recorded, and
		// the closed document takes no new path and joins no shared buffer.
		return nil
	}
	if p.renameTo != "" {
		oldPath := d.Path
		d.Rename(p.renameTo)
		d.SetPreview(false)
		if e.shared != nil {
			// Save As may have renamed a shared owner's buffer (its views follow) or
			// turned a restored conflict copy into a real file (it becomes the owner).
			e.shared.AfterSaveAs(e, d, oldPath, p.renameTo)
		}
	}
	// The note is taken either way. An edit that landed while the write was in flight
	// leaves the status empty, since the buffer is no longer the text that was saved.
	status := d.SavedStatus()
	d.Status = ""
	if !d.Modified() {
		d.Status = status
	}
	return nil
}
