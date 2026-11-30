package document

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A document with a file access never reads the local disk: FollowDisk must leave
// the remote record alone even when a local file at the same path holds the text.
func TestFollowDiskIgnoresLocalFileOfRemoteDocument(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(path, []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d := NewDocument(path, "hello\n")
	d.access = &fakeRangeAccess{}
	remote := DiskState{Exists: true, Size: 6, Mtime: time.Unix(1, 0)}
	d.Disk = remote
	d.FollowDisk(path)
	if !d.Disk.SameAs(remote) {
		t.Errorf("Disk = %+v, want the remote record %+v", d.Disk, remote)
	}
}

func TestFollowDiskLocalDocument(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(path, []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d := NewDocument(path, "hello\n")
	d.Disk = DiskState{Exists: true, Size: 6, Mtime: time.Unix(1, 0)}
	d.FollowDisk(path)
	if !d.Disk.SameAs(DiskStateOf(path)) {
		t.Errorf("Disk = %+v, want the state of the moved file", d.Disk)
	}
}

// A move keeps the bytes of the file, which hold the saved text in the document's
// encoding, byte-order mark and line ending. FollowDisk takes the moved file's state
// for every encoding, so the next save does not report an outside change.
func TestFollowDiskEncodedFile(t *testing.T) {
	t.Parallel()
	tests := []struct {
		Name string
		Data []byte
	}{
		{"utf-8", []byte("héllo\n")},
		{"utf-8 crlf", []byte("a\r\nb\r\n")},
		{"utf-8 bom", []byte("\xef\xbb\xbfhello\n")},
		{"utf-16le bom", []byte{0xff, 0xfe, 'h', 0, 'i', 0, '\n', 0}},
		{"windows-1252", []byte("caf\xe9\n")},
	}
	for _, tc := range tests {
		t.Run(tc.Name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "a.txt")
			if err := os.WriteFile(path, tc.Data, 0o644); err != nil {
				t.Fatal(err)
			}
			d, err := ReadDocument(path, LoadSpec{})
			if err != nil {
				t.Fatal(err)
			}
			moved := filepath.Join(dir, "b.txt")
			if err := os.Rename(path, moved); err != nil {
				t.Fatal(err)
			}
			// A cross-device move writes a new file, with a new time.
			later := time.Now().Add(time.Hour)
			if err := os.Chtimes(moved, later, later); err != nil {
				t.Fatal(err)
			}
			d.FollowDisk(moved)
			if !d.Disk.SameAs(DiskStateOf(moved)) {
				t.Errorf("codec %q: Disk = %+v, want the state of the moved file", d.CodecName(), d.Disk)
			}
		})
	}
}
