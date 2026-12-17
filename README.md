# Scrcpy Batch

一个基于 Fyne 的简洁批量 Android 设备控制工具。通过 ADB 发现设备，使用 scrcpy-server 5.0 在窗口内实时显示多台设备画面，并支持批量执行常用操作与同步触控。

![预览](img/屏幕截图_20261217_203926.png)

## 功能

- 自动发现已连接的 ADB 设备，支持手动 `adb connect IP:端口`
- 在窗口内实时显示多台设备画面（scrcpy-server 5.0 + FFmpeg 解码）
- 多选设备后同步操作：点击/滑动/返回/主页/滚轮/键盘输入
- 批量 ADB 命令：安装 APK、卸载应用、启动/停止应用、Shell、主页/返回/最近任务/电源/音量/唤醒、发送文字
- 任务结果与日志展示，离线设备自动跳过

## 依赖

- Linux（X11/Wayland 桌面环境），Go 1.23+（构建）
- `adb`（Android platform-tools）
- `ffmpeg`

Debian/Ubuntu 可参考：

```bash
sudo apt install adb ffmpeg libgl1-mesa-dev xorg-dev
```

## 构建与运行

```bash
go build -o scrcpy-batch ./
./scrcpy-batch
```

也可直接运行已构建的二进制（如果存在）：`./scrcpy-batch`。

启动后连接手机并开启 USB 调试，设备会自动出现在列表中；勾选多台设备即可同步操控。

## 说明

- 内置 `assets/scrcpy-server`（scrcpy-server 5.0）。
- 默认视频参数：480p / 15fps / 800kbps，可在界面中调整。
- 首版面向 1–12 台设备，实际表现取决于主机与设备性能。

## 致谢

- [scrcpy](https://github.com/Genymobile/scrcpy) / Genymobile
- [Fyne](https://fyne.io/)

## 许可证

MIT（本项目代码）。第三方组件许可证见 `assets/LICENSE-scrcpy`。
