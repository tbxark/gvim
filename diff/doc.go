// Package diff computes line-oriented hunks between two texts with go-udiff's
// LCS (gopls' Myers diff). A Hunk is an insert, a delete or a change with
// zero-based line indexes; the compare view, the review diff's line hunks and
// the plugin gvim.diff service read it. It is a leaf package.
package diff
