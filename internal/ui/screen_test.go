package ui

import (
	"encoding/binary"
	"fyne.io/fyne/v2"
	"scrcpy_batch/internal/scrcpy"
	"testing"
)

func TestGestureKeepsTargets(t *testing.T){
 var a,b [][]byte
 capture:=func(p *[][]byte)func([]byte)bool{return func(msg []byte)bool{*p=append(*p,msg);return true}}
 s:=screen{gesture:targets{{capture(&a),200,400},{capture(&b),480,270}}}
 s.gesture.touch(scrcpy.Down,.5,.75);s.FocusLost();s.DragEnd()
 if len(a)!=2||len(b)!=2||a[1][1]!=scrcpy.Up||b[1][1]!=scrcpy.Up||binary.BigEndian.Uint32(a[0][10:])!=100||binary.BigEndian.Uint32(b[0][10:])!=240{t.Fatal(a,b)}
}

func TestSync(t *testing.T) {
	size := fyne.NewSize(300, 400)
	if _, _, ok := normalize(fyne.NewPos(10, 100), size, 200, 400); ok {
		t.Fatal("hit black border")
	}
	x, y, ok := normalize(fyne.NewPos(150, 300), size, 200, 400)
	if !ok || x != .5 || y != .75 {
		t.Fatal(x, y)
	}
	for _, d := range []struct{ w, h, tx, ty int }{{200, 400, 100, 299}, {480, 270, 240, 202}} {
		b := scrcpy.Touch(0, x, y, d.w, d.h)
		if int(binary.BigEndian.Uint32(b[10:])) != d.tx || int(binary.BigEndian.Uint32(b[14:])) != d.ty {
			t.Fatal(b)
		}
	}
}
