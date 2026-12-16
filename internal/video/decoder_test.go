package video

import (
	"io"
	"strings"
	"testing"
)

func TestFrames(t *testing.T) {
	r := strings.NewReader("abcdEFGHijklMNOPzz")
	for _, want := range []string{"abcdEFGH", "ijklMNOP"} {
		im, e := frame(r, 2, 1)
		if e != nil || string(im.Pix) != want {
			t.Fatal(im, e)
		}
	}
	if _, e := frame(r, 2, 1); e != io.ErrUnexpectedEOF {
		t.Fatal(e)
	}
}
