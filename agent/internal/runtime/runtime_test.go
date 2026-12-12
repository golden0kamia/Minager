package runtime

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"testing"
)

func frame(stream byte, s string) []byte {
	h := make([]byte, 8)
	h[0] = stream
	binary.BigEndian.PutUint32(h[4:], uint32(len(s)))
	return append(h, s...)
}

func TestDemuxLines(t *testing.T) {
	var buf bytes.Buffer
	buf.Write(frame(1, "hello\nwor"))
	buf.Write(frame(2, "err line\n"))
	buf.Write(frame(1, "ld\r\nlast\n"))
	var got []string
	if err := demuxLines(&buf, func(l string) { got = append(got, l) }); err != nil {
		t.Fatal(err)
	}
	want := []string{"hello", "err line", "world", "last"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMemoryLimit(t *testing.T) {
	if got := MemoryLimitBytes(2048); got != (2048+1024)<<20 {
		t.Fatalf("2048 -> %d", got)
	}
	if got := MemoryLimitBytes(8192); got != (8192+2457)<<20 {
		t.Fatalf("8192 -> %d", got)
	}
}
