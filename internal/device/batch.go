package device

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"

	"scrcpy_batch/internal/adb"
)

const (
	Install   = "安装 APK"
	Uninstall = "卸载应用"
	Launch    = "启动应用"
	Stop      = "停止应用"
	Shell     = "Shell"
)

var packageName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)
var component = regexp.MustCompile(`^[A-Za-z0-9_.]+/[A-Za-z0-9_.$]+$`)

func PackageOK(s string) bool { return packageName.MatchString(s) }

type Job func(context.Context, string) (string, error)
type Result struct {
	Serial, Output string
	Err            error
	Skipped        bool
}

// Run keeps the original display order regardless of completion order.
func Run(ctx context.Context, devices []adb.Device, job Job) []Result {
	results := make([]Result, len(devices))
	queue := make(chan int, len(devices))
	for i, d := range devices {
		results[i].Serial = d.Serial
		if d.Online() {
			queue <- i
		} else {
			results[i].Skipped = true
			results[i].Output = d.State
		}
	}
	close(queue)
	var wg sync.WaitGroup
	for range min(4, len(queue)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range queue {
				r := &results[i]
				if ctx.Err() != nil {
					r.Err = ctx.Err()
					continue
				}
				r.Output, r.Err = job(ctx, r.Serial)
			}
		}()
	}
	wg.Wait()
	return results
}

func Action(client adb.Client, name, arg string) Job {
	return func(ctx context.Context, serial string) (string, error) {
		timeout := 30 * time.Second
		if name == Install {
			timeout = 10 * time.Minute
		} else if name == Launch {
			timeout = 15 * time.Second
		}
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		switch name {
		case Shell:
			return client.Shell(ctx, serial, arg)
		case Install:
			return client.Command(ctx, "-s", serial, "install", "-r", "-d", arg)
		}
		if !PackageOK(arg) {
			return "", errors.New("包名格式无效")
		}
		switch name {
		case Uninstall:
			return client.Command(ctx, "-s", serial, "uninstall", arg)
		case Stop:
			return client.Shell(ctx, serial, "am force-stop "+arg)
		case Launch:
			// Launcher activities need not declare CATEGORY_DEFAULT. Resolve the
			// exact component first, then use an explicit intent like a launcher.
			const intent = " -a android.intent.action.MAIN -c android.intent.category.LAUNCHER "
			out, err := client.Shell(ctx, serial, "cmd package resolve-activity --brief"+intent+"-p "+arg)
			if err != nil {return out,err}
			activity := strings.TrimSpace(out[strings.LastIndexByte(out,'\n')+1:])
			if !strings.HasPrefix(activity,arg+"/") || !component.MatchString(activity){return out,errors.New("未找到应用桌面入口")}
			out,err=client.Shell(ctx,serial,"am start -W"+intent+"-n '"+activity+"'")
			if err == nil && (strings.Contains(out, "Error:") || strings.Contains(out, "Status: timeout") || strings.Contains(out, "Exception")) {
				err = errors.New("无法启动应用")
			}
			return out, err
		}
		return "", errors.New("不支持的命令")
	}
}
