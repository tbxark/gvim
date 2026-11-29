package document

import (
	"bytes"
	"testing"
)

func TestDecodeFileBOMlessASCIIUTF16RoundTrip(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		codec string
		data  []byte
	}{
		{"utf-16le-nobom", []byte("h\x00e\x00l\x00l\x00o\x00\n\x00")},
		{"utf-16be-nobom", []byte("\x00h\x00e\x00l\x00l\x00o\x00\n")},
	} {
		t.Run(tc.codec, func(t *testing.T) {
			t.Parallel()
			text, codec, err := decodeFile(tc.data)
			if err != nil {
				t.Fatal(err)
			}
			if text != "hello\n" || codec != tc.codec {
				t.Fatalf("decoded text %q, codec %q; want hello newline in %s", text, codec, tc.codec)
			}
			data, err := encodeText(codec, text)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(data, tc.data) {
				t.Fatalf("roundtrip = % x, want % x", data, tc.data)
			}
		})
	}
}
