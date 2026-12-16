package scrcpy

import (
	"context"
	"os"
	"path/filepath"
	"scrcpy_batch/internal/adb"
	"testing"
	"time"
)

func TestDeviceStream(t *testing.T) {
	serial := os.Getenv("BATCH_TEST_SERIAL")
	if serial == "" {
		t.Skip("set BATCH_TEST_SERIAL for Android test")
	}
	jar, err := filepath.Abs("../../assets/scrcpy-server")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	s := New()
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx, adb.New(), serial, jar, DefaultOptions) }()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			if im := s.Frame(); im != nil {
				t.Log("首帧", im.Bounds())
				if im.Bounds().Empty() {
					t.Fatal("empty frame")
				}
				cancel()
				select {
				case <-done:
					return
				case <-time.After(4 * time.Second):
					t.Fatal("session didn't stop")
				}
			}
		case e := <-done:
			t.Fatalf("session ended before first frame: %v", e)
		case <-ctx.Done():
			t.Fatal("first frame timeout")
		}
	}
}
