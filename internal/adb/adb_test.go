package adb

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"testing/iotest"
)

func TestSnapshots(t *testing.T) {
	r := iotest.OneByteReader(strings.NewReader("0005a\tusb0000"))
	if s, e := readFrame(r); e != nil || s != "a\tusb" {
		t.Fatal(s, e)
	}
	if s, e := readFrame(r); e != nil || s != "" {
		t.Fatal(s, e)
	}
	d := Parse("abc device model:Pixel_8 transport_id:5\n127.0.0.1:5555 unauthorized\nzzz offline\n\n")
	if len(d) != 3 || d[0].Model != "Pixel 8" || d[1].State != "unauthorized" || d[2].Online() {
		t.Fatal(d)
	}
	if e := status(strings.NewReader("FAIL0007offline")); e == nil || e.Error() != "offline" {
		t.Fatal(e)
	}
}
func TestShellStatus(t *testing.T) {
	var b bytes.Buffer
	for _, p := range []struct {
		id byte
		s  string
	}{{1, "foo"}, {2, "oops"}, {3, "\x01"}} {
		b.WriteByte(p.id)
		binary.Write(&b, binary.LittleEndian, uint32(len(p.s)))
		b.WriteString(p.s)
	}
	if out, e := shellResult(&b); e == nil || out != "foooops" {
		t.Fatal(out, e)
	}
	if _, e := shellResult(strings.NewReader("")); e == nil {
		t.Fatal("missing exit status")
	}
}
