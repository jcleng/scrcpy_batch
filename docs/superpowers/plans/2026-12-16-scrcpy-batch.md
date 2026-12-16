# Scrcpy Batch Implementation Plan

**目标**　在 Fyne 中同时展示多台 Android 设备，支持同步输入和批量管理应用。

**架构**　`internal/adb` 负责设备发现、连接和命令，`internal/scrcpy` 维护会话并分离控制与视频，`internal/video` 输出最新帧，`internal/device` 分发任务，`internal/ui` 在 Fyne 事件线程串联状态。用 Go、Fyne、ADB、scrcpy-server 5.0 和外部 FFmpeg 实现。

## 执行顺序

- [ ] 初始化 `go.mod`，校验 `assets/scrcpy-server`，准备 Go、OpenGL、X11、FFmpeg、中文字体及 Xvfb。
- [ ] 在 `internal/adb/adb_test.go` 构造分段快照、未授权设备和 FAIL 响应。运行 `go test ./internal/adb`，实现 `adb.go` 的长度帧、设备跟踪、超时退出、命令输出，再验证。
- [ ] 在 `internal/scrcpy/protocol_test.go` 检查大端编码、触控边界和异常视频长度。实现 `protocol.go`，验证 `go test ./internal/scrcpy`。
- [ ] 在 `internal/video/decoder_test.go` 检查完整帧和截断数据。实现 `decoder.go` 的低延时 FFmpeg 管道和取消清理，运行 `go test ./internal/video`。
- [ ] 在 `internal/scrcpy/session_test.go` 用显式指定的设备测试首帧。实现 `session.go` 的推送、握手、心跳、关键帧和退出流程，运行 `BATCH_TEST_SERIAL=127.0.0.1:5555 go test ./internal/scrcpy -v`。
- [ ] 在 `internal/device/batch_test.go` 验证包名、超时、离线和部分失败，实现 `batch.go`，运行 `go test ./internal/device`。
- [ ] 在 `internal/ui/screen_test.go` 覆盖黑边、手势目标与同步映射。实现 `screen.go`、`window.go`、`actions.go` 和 `main.go`。用 `go test ./...` 和 Xvfb 截图验证设备网格、日志及弹窗。
- [ ] 增加 `README.md`、`Makefile`、`run.sh`。执行 `go vet ./...`、`go test -race ./...`、`make build`，用独立测试 APK 和 redroid 核对运行结果和清理情况。
