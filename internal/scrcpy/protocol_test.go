package scrcpy

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"
)

func TestMessages(t *testing.T) {
	for want, msg := range map[string][]byte{
		"0200fffffffffffffffe0000010f00000000011001e0ffff0000000000000000": Touch(0, 1.2, -1, 272, 480),
		"00000000000300000000000000000001000000030000000000000000":         Key(3),
		"0900000000000000000100000003e4b8ad":                               Paste("中"),
		"010000000161":                                                     Text("a"),
	} {
		if hex.EncodeToString(msg) != want {
			t.Errorf("%x want %s", msg, want)
		}
	}
}
func TestPackets(t *testing.T) {
	r := bytes.NewReader([]byte{128, 0, 0, 0, 0, 0, 1, 16, 0, 0, 1, 224, 64, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2, 1, 2})
	p, e := readPacket(r)
	if e != nil || p.w != 272 || p.h != 480 {
		t.Fatal(p, e)
	}
	p, e = readPacket(r)
	if e != nil || !p.config || len(p.data) != 2 {
		t.Fatal(p, e)
	}
	if _, e = readPacket(strings.NewReader("12345678\xff\xff\xff\xff")); e == nil {
		t.Fatal("accepted oversized packet")
	}
}
