package device

import (
	"context"
	"fmt"
	"os"
	"scrcpy_batch/internal/adb"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestTargets(t *testing.T) {
	if !PackageOK("org.demo_2.App") || PackageOK("abc; id") || PackageOK("a..b") || PackageOK("-r") {
		t.Fatal("package validation")
	}
	var n atomic.Int32
	devices := adb.Parse("a device\nb offline\nc device\nd device\ne device\nf device\ng device\n")
	results := Run(context.Background(), devices, func(ctx context.Context, s string) (string, error) {
		if n.Add(1) > 4 {
			t.Error("too many jobs")
		}
		defer n.Add(-1)
		time.Sleep(time.Millisecond * 5)
		if s == "b" {
			t.Error("ran offline task")
		}
		if s == "c" {
			return "", fmt.Errorf("failed")
		}
		return s, nil
	})
	if len(results) != 7 || results[0].Output != "a" || !results[1].Skipped || results[2].Err == nil || results[6].Output != "g" {
		t.Fatal(results)
	}
}

func TestAppCycle(t *testing.T) {
	serial, apk := os.Getenv("BATCH_TEST_SERIAL"), os.Getenv("BATCH_TEST_APK")
	if serial == "" || apk == "" {
		t.Skip("requires test device and smoke APK")
	}
	const pkg = "io.github.scrcpybatch.smoketest"
	client := adb.New()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	path, err := client.Shell(ctx, serial, "pm list packages "+pkg)
	if err != nil || path != "" {
		t.Fatalf("invalid test device or package already installed %s %v", path, err)
	}
	run := func(action, arg string) string {
		t.Helper()
		out, err := Action(client, action, arg)(ctx, serial)
		if err != nil {
			t.Fatalf("%s %v %s", action, err, out)
		}
		t.Log(action, out)
		return out
	}
	run(Install, apk)
	defer run(Uninstall, pkg)
	run(Launch, pkg)
	if !strings.Contains(run(Shell, "dumpsys activity activities | grep ResumedActivity"), pkg) {
		t.Error("activity not resumed")
	}
	run(Stop, pkg)
	if out := run(Shell, "pidof "+pkg+" || true"); out != "" {
		t.Error("still running", out)
	}
}
