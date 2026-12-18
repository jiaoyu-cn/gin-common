package event

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// TestLoop 验证 supervisor 事件协议解析：写 READY → 读 header+payload → 调 handler → 写 RESULT 2\nOK → 写 READY。
func TestLoop(t *testing.T) {
	payload := "processname:szdt groupname:szdt from_state:STARTING expected:0 pid:12345"
	header := fmt.Sprintf("ver:3.0 server:supervisor serial:1 pool:listener poolserial:1 eventname:PROCESS_STATE_RUNNING len:%d\n", len(payload))
	in := strings.NewReader(header + payload)
	var out bytes.Buffer

	var got Event
	err := Loop(in, &out, HandlerFunc(func(e Event) {
		got = e
	}))
	if err != nil {
		t.Fatalf("Loop 返回错误: %v", err)
	}

	// 事件字段解析
	if got.Type != ProcessStateRunning {
		t.Errorf("Type got %q want %q", got.Type, ProcessStateRunning)
	}
	if got.ProcessName != "szdt" {
		t.Errorf("ProcessName got %q want szdt", got.ProcessName)
	}
	if got.GroupName != "szdt" {
		t.Errorf("GroupName got %q want szdt", got.GroupName)
	}
	if got.FromState != "STARTING" {
		t.Errorf("FromState got %q want STARTING", got.FromState)
	}
	if got.Expected != 0 {
		t.Errorf("Expected got %d want 0", got.Expected)
	}
	if got.Pid != 12345 {
		t.Errorf("Pid got %d want 12345", got.Pid)
	}
	if got.Raw != payload {
		t.Errorf("Raw got %q want %q", got.Raw, payload)
	}

	// stdout 应按协议输出：启动 READY → RESULT 2\nOK → READY
	if got, want := out.String(), "READY\nRESULT 2\nOKREADY\n"; got != want {
		t.Errorf("stdout got %q want %q", got, want)
	}
}

// TestLoop_MultipleEvents 验证连续处理多个事件。
func TestLoop_MultipleEvents(t *testing.T) {
	mkEvent := func(name string) string {
		payload := fmt.Sprintf("processname:app groupname:app from_state:RUNNING expected:1 pid:999")
		return fmt.Sprintf("eventname:%s len:%d\n", name, len(payload)) + payload
	}
	in := strings.NewReader(mkEvent(ProcessStateExited) + mkEvent(ProcessStateStarting))
	var out bytes.Buffer

	var types []string
	err := Loop(in, &out, HandlerFunc(func(e Event) {
		types = append(types, e.Type)
	}))
	if err != nil {
		t.Fatalf("Loop 返回错误: %v", err)
	}
	if len(types) != 2 || types[0] != ProcessStateExited || types[1] != ProcessStateStarting {
		t.Fatalf("事件顺序 got %v want [EXITED, STARTING]", types)
	}
	// 启动 READY + 2 次 (RESULT 2\nOK + READY)
	if got, want := out.String(), "READY\nRESULT 2\nOKREADY\nRESULT 2\nOKREADY\n"; got != want {
		t.Errorf("stdout got %q want %q", got, want)
	}
}

// TestLoop_HandlerPanic 验证 handler panic 不影响 listener 主流程。
func TestLoop_HandlerPanic(t *testing.T) {
	payload := "processname:app groupname:app from_state:STARTING expected:0 pid:1"
	header := fmt.Sprintf("eventname:PROCESS_STATE_RUNNING len:%d\n", len(payload))
	in := strings.NewReader(header + payload)
	var out bytes.Buffer

	called := false
	err := Loop(in, &out, HandlerFunc(func(e Event) {
		called = true
		panic("boom")
	}))
	if err != nil {
		t.Fatalf("handler panic 后 Loop 不应返回错误: %v", err)
	}
	if !called {
		t.Fatal("handler 未被调用")
	}
	if got, want := out.String(), "READY\nRESULT 2\nOKREADY\n"; got != want {
		t.Errorf("panic 后仍应正常确认并写 READY, got %q want %q", got, want)
	}
}

// TestLoop_BlankLinesAndInvalidLen 验证空白 header 行被忽略，且非法 len 返回错误。
func TestLoop_BlankLinesAndInvalidLen(t *testing.T) {
	// 仅空白行（如 echo "" 输入）：只输出一次初始 READY，不触发 handler
	var out bytes.Buffer
	called := 0
	if err := Loop(strings.NewReader("\n  \n"), &out, HandlerFunc(func(e Event) {
		called++
	})); err != nil {
		t.Fatalf("空白行不应报错: %v", err)
	}
	if called != 0 {
		t.Errorf("空白行不应触发 handler, called=%d", called)
	}
	if got, want := out.String(), "READY\n"; got != want {
		t.Errorf("空白行 stdout got %q want %q", got, want)
	}

	// 负 len 应报错而非 panic
	out.Reset()
	err := Loop(strings.NewReader("eventname:PROCESS_STATE_RUNNING len:-1\n"), &out, HandlerFunc(func(e Event) {}))
	if err == nil {
		t.Fatal("负 len 应返回错误")
	}
}
