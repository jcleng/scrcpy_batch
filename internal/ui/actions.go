package ui

import (
 "context"
 "fmt"
 "os"
 "path/filepath"
 "strings"
 "time"

 "fyne.io/fyne/v2"
 "fyne.io/fyne/v2/dialog"
 "fyne.io/fyne/v2/theme"
 "fyne.io/fyne/v2/widget"
 "scrcpy_batch/internal/adb"
 "scrcpy_batch/internal/device"
 "scrcpy_batch/internal/scrcpy"
)

func (w *window) toolbar() *widget.Toolbar {
 return widget.NewToolbar(
  widget.NewToolbarAction(theme.HomeIcon(), func() { w.batch(3, "主页") }),
  widget.NewToolbarAction(theme.NavigateBackIcon(), func() { w.batch(4, "返回") }),
  widget.NewToolbarAction(theme.MediaSkipPreviousIcon(), func() { w.batch(187, "最近任务") }),
  widget.NewToolbarAction(theme.ContentAddIcon(), func() { w.batch(26, "电源") }),
  widget.NewToolbarAction(theme.VolumeUpIcon(), func() { w.batch(24, "音量+") }),
  widget.NewToolbarAction(theme.VolumeDownIcon(), func() { w.batch(25, "音量-") }),
  widget.NewToolbarSeparator(),
  widget.NewToolbarAction(theme.UploadIcon(), w.install),
  widget.NewToolbarAction(theme.DeleteIcon(), w.uninstall),
  widget.NewToolbarAction(theme.MediaPlayIcon(), w.launch),
  widget.NewToolbarAction(theme.MediaStopIcon(), w.stop),
  widget.NewToolbarSeparator(),
  widget.NewToolbarAction(theme.FileTextIcon(), w.text),
  widget.NewToolbarAction(theme.ComputerIcon(), w.shell),
  widget.NewToolbarAction(theme.ViewRefreshIcon(), w.unlock),
 )
}
func (w *window) batch(code uint32, name string) {
 targets := w.live()
 if len(targets) == 0 {
  w.notice("请先选择设备")
  return
 }
 msg := fmt.Sprintf("已在 %d 台设备执行 %s", len(targets), name)
 w.log(msg)
 for _, t := range targets {
  t.send(scrcpy.Key(code))
 }
}

func (w *window) install() {
 dialog.NewFileOpen(func(reader fyne.URIReadCloser, _ error) {
  if reader == nil {
   return
  }
  defer reader.Close()
  ext := filepath.Ext(reader.URI().Path())
  if ext != ".apk" && ext != ".APK" {
   w.notice("只支持 APK 文件")
   return
  }
  w.batchAction(device.Install, reader.URI().Path())
 }, w).Show()
}
func (w *window) uninstall() {
 w.prompt("卸载应用", "包名", "", func(pkg string) { w.batchAction(device.Uninstall, pkg) })
}
func (w *window) launch() {
 w.prompt("启动应用", "包名", "", func(pkg string) { w.batchAction(device.Launch, pkg) })
}
func (w *window) stop() {
 w.prompt("停止应用", "包名", "", func(pkg string) { w.batchAction(device.Stop, pkg) })
}
func (w *window) text() {
 w.prompt("发送文字", "内容", "", func(t string) { w.broadcast(scrcpy.Paste(t)) })
}
func (w *window) shell() {
 w.prompt("Shell", "命令", "", func(cmd string) { w.batchAction(device.Shell, cmd) })
}
func (w *window) unlock() { w.batch(224, "唤醒") }

func (w *window) prompt(title, hint, defaultValue string, ok func(string)) {
 input := widget.NewEntry()
 input.SetText(defaultValue)
 form := widget.NewForm(widget.NewFormItem(hint, input))
 dialog.ShowCustomConfirm(title, "确定", "取消", form, func(v bool) { if v { ok(input.Text) } }, w)
}

func (w *window) notice(msg string) { dialog.ShowInformation("提示", msg, w) }

func (w *window) broadcast(msg []byte) {
 targets := w.live()
 if len(targets) == 0 {
  w.notice("请先选择设备")
  return
 }
 w.log(fmt.Sprintf("发送到 %d 台设备", len(targets)))
 for _, t := range targets {
  t.send(msg)
 }
}

func (w *window) batchAction(name, arg string) {
 var devices []adb.Device
 for _, t := range w.tiles {
  if t.check.Checked && t.info.Online() {
   devices = append(devices, t.info)
  }
 }
 if len(devices) == 0 {
  w.notice("请选择在线设备")
  return
 }
 w.async(func() {
  var results []string
  others := w.cancelBusy()
  defer others()
  defer w.log(fmt.Sprintf("%s 完成（%d 台设备）", name, len(results)))
  for _, r := range device.Run(w.ctx, devices, device.Action(w.adb, name, arg)) {
   line := r.Serial
   if r.Skipped {
    line += " 跳过（" + r.Output + "）"
   } else if r.Err != nil {
    line += " 失败 "
   } else {
    line += " 成功"
   }
   if r.Output != "" {
    line += " " + r.Output[:min(len(r.Output), 200)]
   }
   results = append(results, line)
  }
  w.post(func() { dialog.ShowInformation(name, fmt.Sprintf("\n%s", strings.Join(results, "\n")), w) })
 })
}

func (w *window) cancelBusy() func() {
 w.busy = true
 cancel := context.AfterFunc(w.ctx, func() { w.post(func() { w.busy = false }) })
 return func() { cancel(); w.post(func() { w.busy = false }) }
}
func (w *window) connect() {
 w.prompt("连接设备", "地址", "", func(addr string) {
  if !strings.HasPrefix(addr, "tcp:") {
   addr = "tcp:" + addr
  }
  w.async(func() { out, _ := w.adb.Command(w.ctx, "connect", addr); w.log(out) })
 })
}
func (w *window) settings() {
 size := widget.NewSelect([]string{"360p", "480p", "720p"}, nil)
 size.SetSelectedIndex([]int{0, 1, 2}[w.options.Size/160-2])
 dialog.ShowCustomConfirm("画质设置", "确定", "取消", widget.NewForm(
  widget.NewFormItem("长边", size),
  widget.NewFormItem("码率", widget.NewEntry()),
  widget.NewFormItem("帧率", widget.NewEntry()),
 ), func(bool) {}, w)
}