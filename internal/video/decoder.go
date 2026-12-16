// Package video decodes one Annex B H.264 stream at a time.
package video

import (
	"context"
	"fmt"
	"image"
	"io"
	"os/exec"
	"strings"
)

func frame(r io.Reader, w, h int) (*image.RGBA, error) {
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	_, err := io.ReadFull(r, im.Pix)
	return im, err
}

type Decoder struct {
	input  io.WriteCloser
	cancel context.CancelFunc
	Done   chan struct{}
	Err    error // available after Done closes
}

func Start(ctx context.Context, w, h int, publish func(*image.RGBA)) (*Decoder, error) {
	ctx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-xerror",
		"-threads", "1", "-flags", "low_delay", "-probesize", "32", "-analyzeduration", "0", "-f", "h264", "-i", "pipe:0",
		"-an", "-vsync", "0", "-threads", "1", "-pix_fmt", "rgba", "-f", "rawvideo", "pipe:1")
	var log strings.Builder
	cmd.Stderr = &log
	in, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		cancel()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("无法启动 ffmpeg，请检查 PATH：%w", err)
	}
	d := &Decoder{input: in, cancel: cancel, Done: make(chan struct{})}
	go func() {
		defer close(d.Done)
		for {
			im, err := frame(out, w, h)
			if err != nil {
				break
			}
			publish(im)
		}
		in.Close()
		err := cmd.Wait()
		d.Err = fmt.Errorf("FFmpeg 结束 (%v) %s", err, strings.TrimSpace(log.String()))
	}()
	return d, nil
}

func (d *Decoder) Feed(data []byte) error {
	// Signal the end of the current access unit even when Android stops sending
	// frames on a static screen. Otherwise the parser waits for the next picture.
	_, err := d.input.Write(append(data, 0, 0, 0, 1, 9, 0xf0))
	return err
}
func (d *Decoder) Close() { d.cancel(); <-d.Done }
