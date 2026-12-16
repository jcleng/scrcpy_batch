package scrcpy

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"scrcpy_batch/internal/adb"
	"scrcpy_batch/internal/video"
)

type Options struct{ Size, FPS, Bitrate int }

var DefaultOptions = Options{480, 15, 800000}

// Session owns one server, one control writer and the most recent complete frame.
type Session struct {
	latest   atomic.Pointer[image.RGBA]
	messages chan []byte
	done     chan struct{}
}

func New() *Session                   { return &Session{messages: make(chan []byte, 128), done: make(chan struct{})} }
func (s *Session) Frame() *image.RGBA { return s.latest.Load() }
func (s *Session) Send(msg []byte) bool {
	select {
	case <-s.done:
		return false
	default:
	}
	// Reserve room for UP and key events when the transport is congested.
	if len(msg) == 32 && msg[0] == 2 && msg[1] == Move && len(s.messages) > 8 {
		return true
	}
	select {
	case s.messages <- msg:
		return true
	default:
		return false
	}
}

func (s *Session) writeControl(ctx context.Context, c net.Conn) error {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		var msg []byte
		select {
		case <-ctx.Done():
			return ctx.Err()
		case msg = <-s.messages:
		case <-tick.C:
			msg = Text("")
		}
		c.SetWriteDeadline(time.Now().Add(4 * time.Second))
		if _, err := c.Write(msg); err != nil {
			return err
		}
	}
}

func openVideo(ctx context.Context, a adb.Client, serial, name string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	for {
		c, e := a.Open(ctx, serial, name)
		if e == nil {
			c.SetReadDeadline(time.Now().Add(2 * time.Second))
			var dummy [1]byte
			_, e = io.ReadFull(c, dummy[:])
			if e == nil && dummy[0] == 0 {
				c.SetReadDeadline(time.Time{})
				return c, nil
			}
			c.Close()
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("连接视频超时 (%v)", e)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (s *Session) Run(parent context.Context, a adb.Client, serial, jar string, o Options) (err error) {
	defer close(s.done)
	defer s.latest.Store(nil)
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	var id [4]byte
	if _, err = rand.Read(id[:]); err != nil {
		return err
	}
	id[0] &= 0x7f
	scid := fmt.Sprintf("%x", id)
	name := "localabstract:scrcpy_" + scid
	remote := "/data/local/tmp/scrcpy-batch-" + scid + ".jar"
	push, stop := context.WithTimeout(ctx, 30*time.Second)
	out, err := a.Command(push, "-s", serial, "push", jar, remote)
	stop()
	if err != nil {
		return fmt.Errorf("推送 scrcpy-server 失败 %s %w", out, err)
	}
	cmd := fmt.Sprintf("shell:CLASSPATH=%s app_process / com.genymobile.scrcpy.Server 5.0 scid=%s audio=false tunnel_forward=true clipboard_autosync=false max_size=%d max_fps=%d video_bit_rate=%d video_codec_options=repeat-previous-frame-after:long=1000000", remote, scid, o.Size, o.FPS, o.Bitrate)
	shell, err := a.Open(ctx, serial, cmd)
	if err != nil {
		return err
	}
	var logs strings.Builder
	var workers sync.WaitGroup
	workers.Add(1)
	go func() {
		defer workers.Done()
		io.Copy(&logs, io.LimitReader(shell, 32768))
		io.Copy(io.Discard, shell)
		cancel()
	}()
	defer func() {
		cancel()
		shell.Close()
		workers.Wait()
		if err != nil && parent.Err() == nil && logs.Len() > 0 {
			err = fmt.Errorf("%w\n%s", err, strings.TrimSpace(logs.String()))
		}
	}()
	stream, err := openVideo(ctx, a, serial, name)
	if err != nil {
		return err
	}
	defer stream.Close()
	control, err := a.Open(ctx, serial, name)
	if err != nil {
		return err
	}
	defer control.Close()
	stopIO := context.AfterFunc(ctx, func() { stream.Close(); control.Close() })
	defer stopIO()
	workers.Add(2)
	go func() { defer workers.Done(); io.Copy(io.Discard, control); cancel() }()
	go func() { defer workers.Done(); s.writeControl(ctx, control); cancel() }()
	stream.SetReadDeadline(time.Now().Add(10 * time.Second))
	var head [68]byte
	if _, err = io.ReadFull(stream, head[:]); err != nil {
		return fmt.Errorf("读取视频头失败 %w", err)
	}
	if string(head[64:]) != "h264" {
		return fmt.Errorf("设备未提供 H.264 视频，编码标识 %x", head[64:])
	}
	packets := make(chan packet, 1)
	readErr := make(chan error, 1)
	workers.Add(1)
	go func() {
		defer workers.Done()
		for {
			p, e := readPacket(stream)
			if e != nil {
				readErr <- e
				return
			}
			select {
			case packets <- p:
			case <-ctx.Done():
				return
			}
		}
	}()
	stream.SetReadDeadline(time.Time{})
	return s.decode(ctx, packets, readErr)
}

func (s *Session) decode(ctx context.Context, packets <-chan packet, readErr <-chan error) error {
	var decoder *video.Decoder
	var ended <-chan struct{}
	var w, h, retries int
	var config []byte
	first := time.NewTimer(8 * time.Second)
	defer first.Stop()
	closeDecoder := func() {
		if decoder != nil {
			decoder.Close()
			decoder = nil
			ended = nil
		}
		s.latest.Store(nil)
	}
	defer closeDecoder()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case e := <-readErr:
			return fmt.Errorf("视频中断 %w", e)
		case <-first.C:
			if s.Frame() != nil {
				retries = 0
				continue
			}
			if retries >= 2 {
				return errors.New("未收到解码画面，请检查设备编码器")
			}
		case <-ended:
			if retries >= 2 {
				return decoder.Err
			}
		case p := <-packets:
			if p.w != 0 {
				closeDecoder()
				w, h = p.w, p.h
				config = nil
				first.Reset(8 * time.Second)
				continue
			}
			if p.config {
				config = p.data
				continue
			}
			if decoder == nil {
				if w == 0 || !p.key {
					continue
				}
				d, e := video.Start(ctx, w, h, s.latest.Store)
				if e != nil {
					return e
				}
				decoder = d
				ended = d.Done
			}
			data := p.data
			if p.key {
				data = append(append([]byte(nil), config...), data...)
			}
			if e := decoder.Feed(data); e == nil {
				continue
			} else if retries >= 2 {
				return fmt.Errorf("解码失败 %w", e)
			}
		}
		closeDecoder()
		retries++
		first.Reset(8 * time.Second)
		s.Send([]byte{17}) // RESET_VIDEO
	}
}
