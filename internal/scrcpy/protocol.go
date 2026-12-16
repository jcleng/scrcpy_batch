// Package scrcpy implements the wire format of scrcpy-server 5.0.
package scrcpy

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
)

var be = binary.BigEndian

type packet struct {
	w, h        int
	config, key bool
	data        []byte
}

func readPacket(r io.Reader) (packet, error) {
	var b [12]byte
	if _, e := io.ReadFull(r, b[:]); e != nil {
		return packet{}, e
	}
	n := be.Uint32(b[8:])
	if b[0]&0x80 != 0 {
		w, h := int(be.Uint32(b[4:])), int(n)
		if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
			return packet{}, fmt.Errorf("画面尺寸无效 %dx%d", w, h)
		}
		return packet{w: w, h: h}, nil
	}
	if n > 16<<20 {
		return packet{}, fmt.Errorf("视频包过大 %d", n)
	}
	p := packet{config: b[0]&0x40 != 0, key: b[0]&0x20 != 0, data: make([]byte, n)}
	_, err := io.ReadFull(r, p.data)
	return p, err
}

func Key(code uint32) []byte {
	b := make([]byte, 28)
	b[15] = 1
	be.PutUint32(b[2:], code)
	be.PutUint32(b[16:], code)
	return b
}
func Text(s string) []byte {
	b := []byte{1}
	b = be.AppendUint32(b, uint32(len(s)))
	return append(b, s...)
}
func Paste(s string) []byte {
	b := make([]byte, 14)
	b[0] = 9
	b[9] = 1
	be.PutUint32(b[10:], uint32(len(s)))
	return append(b, s...)
}
func DisplayPower(on bool) []byte {
	if on {
		return []byte{10, 1}
	}
	return []byte{10, 0}
}

func position(b []byte, x, y float64, w, h int) {
	pixel := func(n float64, length int) uint32 { return uint32(math.Round(max(0, min(1, n)) * float64(length-1))) }
	be.PutUint32(b, pixel(x, w))
	be.PutUint32(b[4:], pixel(y, h))
	be.PutUint16(b[8:], uint16(w))
	be.PutUint16(b[10:], uint16(h))
}

const (
	Down byte = iota
	Up
	Move
)

func Touch(action byte, x, y float64, w, h int) []byte {
	b := make([]byte, 32)
	b[0] = 2
	b[1] = action
	be.PutUint64(b[2:], ^uint64(1)) // -2 is scrcpy's generic finger pointer.
	position(b[10:], x, y, w, h)
	if action != Up {
		be.PutUint16(b[22:], 0xffff)
	}
	return b
}

func Scroll(x, y, dx, dy float64, w, h int) []byte {
	fixed := func(v float64) uint16 { return uint16(int16(max(-32768, min(32767, math.Round(v*2048))))) }
	b := make([]byte, 21)
	b[0] = 3
	position(b[1:], x, y, w, h)
	be.PutUint16(b[13:], fixed(dx))
	be.PutUint16(b[15:], fixed(dy))
	return b
}
