// Package event 实现 supervisor eventlistener 协议，供长驻 listener 复用。
//
// supervisor eventlistener 协议（状态机 ACKNOWLEDGED → READY → BUSY → ACKNOWLEDGED）：
//   - listener 启动后向 stdout 写 "READY\n" 表示可接收事件
//   - supervisor 向 listener 的 stdin 写一行 header（key:value 形式），随后写 len 字节 payload
//   - listener 处理完事件后先写 "RESULT 2\nOK"（无尾随换行）回到 ACKNOWLEDGED，再写 "READY\n" 接收下一条
//
// header 示例：
//
//	ver:3.0 server:supervisor serial:21 pool:listener poolserial:1 eventname:PROCESS_STATE_RUNNING len:54
//
// PROCESS_STATE_* 的 payload 示例：
//
//	processname:szdt groupname:szdt from_state:STARTING expected:0 pid:12345
package event

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// 常用事件类型
const (
	ProcessStateStarting = "PROCESS_STATE_STARTING" // 进程正在启动
	ProcessStateRunning  = "PROCESS_STATE_RUNNING"  // 进程已运行（启动成功）
	ProcessStateBackoff  = "PROCESS_STATE_BACKOFF"  // 启动失败进入退避
	ProcessStateStopping = "PROCESS_STATE_STOPPING" // 正在停止
	ProcessStateExited   = "PROCESS_STATE_EXITED"   // 进程退出（expected=1 正常退出，0 异常）
	ProcessStateStopped  = "PROCESS_STATE_STOPPED"  // 已停止
	ProcessStateFatal    = "PROCESS_STATE_FATAL"    // 持续启动失败，标记为 fatal
)

// Event 解析后的事件。
type Event struct {
	Type        string // 事件类型，即 header 的 eventname
	ProcessName string // payload 的 processname
	GroupName   string // payload 的 groupname
	FromState   string // payload 的 from_state
	Expected    int    // payload 的 expected（1=预期退出，0=异常退出）
	Pid         int    // payload 的 pid
	Raw         string // 原始 payload，供自定义解析
}

// Handler 事件处理器。
type Handler interface {
	Handle(e Event)
}

// HandlerFunc 函数适配 Handler。
type HandlerFunc func(Event)

func (f HandlerFunc) Handle(e Event) { f(e) }

// Loop 运行 supervisor eventlistener 协议循环。
// 从 in 读事件、按协议向 out 写 READY 与 RESULT 2\nOK；每收到一个事件调用 handler。
// 阻塞直到 in EOF（supervisor 关闭 listener）或读取出错。
//
// 典型用法：长驻命令中调用 event.Loop(os.Stdin, os.Stdout, event.HandlerFunc(func(e event.Event) { ... }))
func Loop(in io.Reader, out io.Writer, handler Handler) error {
	w := bufio.NewWriter(out)
	r := bufio.NewReader(in)

	// 启动先声明 READY
	if err := writeFrame(w, "READY\n"); err != nil {
		return err
	}

	for {
		// 读 header 行（supervisor 以 \n 结尾发送一行 header）
		header, err := r.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return fmt.Errorf("读 header 失败: %w", err)
		}
		if strings.TrimSpace(header) == "" {
			continue
		}
		fields := parseHeader(header)

		eventName := fields["eventname"]
		length := 0
		if rawLen := fields["len"]; rawLen != "" {
			var convErr error
			length, convErr = strconv.Atoi(rawLen)
			if convErr != nil || length < 0 {
				return fmt.Errorf("无效 header len %q", rawLen)
			}
		}

		// 读 length 字节 payload
		payload := make([]byte, length)
		if length > 0 {
			if _, err := io.ReadFull(r, payload); err != nil {
				return fmt.Errorf("读 payload 失败: %w", err)
			}
		}

		// 交给 handler（panic 隔离，避免 listener 进程整体崩溃；仍回 RESULT OK 防止同一事件死循环重投）
		func() {
			defer func() { _ = recover() }()
			handler.Handle(Event{
				Type:        eventName,
				ProcessName: payloadField(payload, "processname"),
				GroupName:   payloadField(payload, "groupname"),
				FromState:   payloadField(payload, "from_state"),
				Expected:    payloadInt(payload, "expected"),
				Pid:         payloadInt(payload, "pid"),
				Raw:         string(payload),
			})
		}()

		// 先回 RESULT 2\nOK（无尾随换行）完成当前事件确认，再发 READY\n 接收下一条
		if err := writeFrame(w, "RESULT 2\nOK"); err != nil {
			return err
		}
		if err := writeFrame(w, "READY\n"); err != nil {
			return err
		}
	}
}

// writeFrame 向 supervisor stdout 写入协议帧并立即 flush。
func writeFrame(w *bufio.Writer, frame string) error {
	if _, err := w.WriteString(frame); err != nil {
		return fmt.Errorf("写协议帧失败: %w", err)
	}
	if err := w.Flush(); err != nil {
		return fmt.Errorf("flush 协议帧失败: %w", err)
	}
	return nil
}

// parseHeader 解析 header 行为 map，如 "ver:3.0 server:supervisor ... eventname:PROCESS_STATE_RUNNING len:54"
func parseHeader(line string) map[string]string {
	m := map[string]string{}
	for _, f := range strings.Fields(strings.TrimSpace(line)) {
		if idx := strings.IndexByte(f, ':'); idx > 0 {
			m[f[:idx]] = f[idx+1:]
		}
	}
	return m
}

// payloadField 从 payload（processname:xx groupname:yy ...）取字段值
func payloadField(payload []byte, key string) string {
	prefix := key + ":"
	for _, f := range strings.Fields(string(payload)) {
		if strings.HasPrefix(f, prefix) {
			return strings.TrimPrefix(f, prefix)
		}
	}
	return ""
}

// payloadInt 取 payload 字段并转 int
func payloadInt(payload []byte, key string) int {
	v := payloadField(payload, key)
	n, _ := strconv.Atoi(v)
	return n
}
