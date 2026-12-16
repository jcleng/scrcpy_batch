// Package adb speaks to the local ADB server. Each service owns its connection.
package adb

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Device struct{ Serial, Model, State string }

func (d Device) Online() bool { return d.State == "device" }

func Parse(snapshot string) []Device {
	var devices []Device
	for _, line := range strings.Split(snapshot, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		d := Device{Serial: fields[0], State: fields[1]}
		for _, f := range fields[2:] {
			if model, ok := strings.CutPrefix(f, "model:"); ok {
				d.Model = strings.ReplaceAll(model, "_", " ")
			}
		}
		devices = append(devices, d)
	}
	return devices
}

type Client struct{ binary, address string }

func New() Client {
	port := os.Getenv("ANDROID_ADB_SERVER_PORT")
	if port == "" {
		port = "5037"
	}
	path := os.Getenv("ADB")
	if path == "" {
		exe, _ := os.Executable()
		for _, candidate := range []string{"adb", filepath.Join(filepath.Dir(exe), "vendor", "adb"), "./vendor/adb"} {
			if found, e := exec.LookPath(candidate); e == nil {
				path = found
				break
			}
		}
	}
	return Client{path, net.JoinHostPort("127.0.0.1", port)}
}

func (c Client) Command(ctx context.Context, args ...string) (string, error) {
	if c.binary == "" {
		return "", errors.New("找不到 adb，请安装 Android platform-tools 或设置 ADB 路径")
	}
	cmd := exec.CommandContext(ctx, c.binary, args...)
	cmd.WaitDelay = time.Second
	data, err := cmd.CombinedOutput()
	out := strings.TrimSpace(string(data))
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	if err == nil && len(args) > 0 && args[0] == "connect" && !strings.Contains(out, "connected to ") {
		err = errors.New("连接失败")
	}
	return out, err
}

func readFrame(r io.Reader) (string, error) {
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return "", err
	}
	n, err := strconv.ParseUint(string(head[:]), 16, 16)
	if err != nil {
		return "", err
	}
	data := make([]byte, n)
	_, err = io.ReadFull(r, data)
	return string(data), err
}

func status(r io.Reader) error {
	var b [4]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return err
	}
	switch string(b[:]) {
	case "OKAY":
		return nil
	case "FAIL":
		msg, err := readFrame(r)
		if err != nil {
			return err
		}
		return errors.New(msg)
	default:
		return fmt.Errorf("ADB 响应无效 %q", b)
	}
}

func (c Client) Open(ctx context.Context, serial, service string) (net.Conn, error) {
	dial := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dial.DialContext(ctx, "tcp", c.address)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	conn.SetDeadline(time.Now().Add(8 * time.Second))
	requests := []string{service}
	if serial != "" {
		requests = []string{"host:transport:" + serial, service}
	}
	for _, req := range requests {
		if len(req) > 65535 {
			conn.Close()
			return nil, errors.New("ADB 命令过长")
		}
		if _, err = fmt.Fprintf(conn, "%04x%s", len(req), req); err == nil {
			err = status(conn)
		}
		if err != nil {
			conn.Close()
			return nil, err
		}
	}
	conn.SetDeadline(time.Time{})
	return conn, nil
}

func (c Client) Track(ctx context.Context, changed func([]Device)) error {
	start, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if out, err := c.Command(start, "start-server"); err != nil {
		return fmt.Errorf("%w %s", err, out)
	}
	conn, err := c.Open(ctx, "", "host:track-devices-l")
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	for {
		s, e := readFrame(conn)
		if e != nil {
			return e
		}
		changed(Parse(s))
	}
}

// shell,v2 carries stdout, stderr and the remote exit status separately.
func shellResult(r io.Reader) (string, error) {
	var out strings.Builder
	var head [5]byte
	for {
		if _, e := io.ReadFull(r, head[:]); e != nil {
			return out.String(), e
		}
		n := binary.LittleEndian.Uint32(head[1:])
		if n > 1<<20 {
			return out.String(), errors.New("ADB Shell 响应过长")
		}
		data := make([]byte, n)
		if _, e := io.ReadFull(r, data); e != nil {
			return out.String(), e
		}
		switch head[0] {
		case 1, 2:
			if out.Len() < 65536 {
				out.Write(data[:min(len(data), 65536-out.Len())])
				if out.Len() == 65536 {
					out.WriteString("\n（输出已截断）")
				}
			}
		case 3:
			if len(data) != 1 {
				return out.String(), errors.New("ADB 退出状态无效")
			}
			var err error
			if data[0] != 0 {
				err = fmt.Errorf("退出码 %d", data[0])
			}
			return strings.TrimSpace(out.String()), err
		}
	}
}

func (c Client) Shell(ctx context.Context, serial, cmd string) (string, error) {
	conn, err := c.Open(ctx, serial, "shell,v2,raw:"+cmd)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	out, err := shellResult(conn)
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	return out, err
}
