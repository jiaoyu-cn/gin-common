package supervisor

import (
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
)

// Program 描述 supervisor 的 [program:name] 段。
type Program struct {
	Name           string            // program 名，如 szdt
	Command        string            // 启动命令（二进制绝对路径 + 参数）
	Directory      string            // 工作目录
	User           string            // 运行用户
	Environment    map[string]string // 环境变量
	Autostart      bool              // supervisord 启动时是否自动拉起
	Autorestart    bool              // 异常退出是否自动重启
	StartSecs      int               // 启动后存活该秒数才认为成功
	StartRetries   int               // 启动失败（未活过 StartSecs）的重试次数，耗尽后进入 FATAL
	StopWaitSecs   int               // stop 后等待优雅退出的秒数
	RedirectStderr bool              // stderr 重定向到 stdout
	StdoutLogFile  string            // stdout 日志路径
	Priority       int               // 启动优先级（小先启动）
}

// ApplyDefaults 填充合理默认值，零值字段会被补齐。
func (p *Program) ApplyDefaults() {
	if p.StartSecs == 0 {
		p.StartSecs = 3
	}
	if p.StartRetries == 0 {
		p.StartRetries = 3
	}
	if p.StopWaitSecs == 0 {
		p.StopWaitSecs = 10
	}
}

// Render 渲染为 [program:name] ini 段。
func (p *Program) Render() string {
	p.ApplyDefaults()
	var b strings.Builder
	fmt.Fprintf(&b, "[program:%s]\n", p.Name)
	fmt.Fprintf(&b, "command=%s\n", p.Command)
	if p.Directory != "" {
		fmt.Fprintf(&b, "directory=%s\n", p.Directory)
	}
	if p.User != "" {
		fmt.Fprintf(&b, "user=%s\n", p.User)
	}
	if len(p.Environment) > 0 {
		fmt.Fprintf(&b, "environment=%s\n", renderEnv(p.Environment))
	}
	fmt.Fprintf(&b, "autostart=%v\n", p.Autostart)
	fmt.Fprintf(&b, "autorestart=%v\n", p.Autorestart)
	fmt.Fprintf(&b, "startsecs=%d\n", p.StartSecs)
	fmt.Fprintf(&b, "startretries=%d\n", p.StartRetries)
	fmt.Fprintf(&b, "stopwaitsecs=%d\n", p.StopWaitSecs)
	fmt.Fprintf(&b, "redirect_stderr=%v\n", p.RedirectStderr)
	if p.StdoutLogFile != "" {
		fmt.Fprintf(&b, "stdout_logfile=%s\n", p.StdoutLogFile)
	}
	fmt.Fprintf(&b, "priority=%d\n", p.Priority)
	return b.String()
}

// EventListener 描述 supervisor 的 [eventlistener:name] 段。
// eventlistener 是长驻进程，遵循 supervisor 事件协议，由 events 指定订阅的事件类型。
type EventListener struct {
	Name        string   // eventlistener 名，如 szdt-notify
	Command     string   // listener 程序命令（长驻，实现事件协议）
	Directory   string   // 工作目录（避免 supervisord 默认在 / 下找不到相对路径配置）
	Events      []string // 订阅的事件，如 PROCESS_STATE_RUNNING
	User        string   // 运行用户
	Autorestart bool     // 异常退出是否自动重启
	BufferSize  int      // 事件缓冲队列大小
	StartSecs   int      // 启动后存活该秒数才认为成功（listener 一般设 0）
	Priority    int      // 启动优先级（listener 通常设负数先启动）
}

// ApplyDefaults 填充合理默认值。
func (e *EventListener) ApplyDefaults() {
	if e.BufferSize == 0 {
		e.BufferSize = 10
	}
}

// Render 渲染为 [eventlistener:name] ini 段。
func (e *EventListener) Render() string {
	e.ApplyDefaults()
	var b strings.Builder
	fmt.Fprintf(&b, "[eventlistener:%s]\n", e.Name)
	fmt.Fprintf(&b, "command=%s\n", e.Command)
	if e.Directory != "" {
		fmt.Fprintf(&b, "directory=%s\n", e.Directory)
	}
	fmt.Fprintf(&b, "events=%s\n", strings.Join(e.Events, ","))
	if e.User != "" {
		fmt.Fprintf(&b, "user=%s\n", e.User)
	}
	fmt.Fprintf(&b, "autorestart=%v\n", e.Autorestart)
	fmt.Fprintf(&b, "buffer_size=%d\n", e.BufferSize)
	fmt.Fprintf(&b, "startsecs=%d\n", e.StartSecs)
	fmt.Fprintf(&b, "priority=%d\n", e.Priority)
	return b.String()
}

// Config 一个 supervisor conf 文件，可包含多个 program 与 eventlistener 段。
type Config struct {
	Programs       []*Program
	EventListeners []*EventListener
}

// Render 拼接所有段为完整 conf 文本。
func (c *Config) Render() string {
	var b strings.Builder
	for _, p := range c.EventListeners {
		b.WriteString(p.Render())
		b.WriteByte('\n')
	}
	for _, p := range c.Programs {
		b.WriteString(p.Render())
		b.WriteByte('\n')
	}
	return b.String()
}

// WriteToFile 将配置写入 path（覆盖）。
func (c *Config) WriteToFile(path string) error {
	return os.WriteFile(path, []byte(c.Render()), 0644)
}

// renderEnv 按 key 排序渲染 environment 行的值：KEY1="val1",KEY2="val2"
func renderEnv(env map[string]string) string {
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf(`%s=%q`, k, env[k]))
	}
	return strings.Join(parts, ",")
}

// Ctl 封装 supervisorctl 调用。系统级部署时 jiaoyu 用户需 UseSudo=true 并配 sudoers 免密。
type Ctl struct {
	BinPath string // supervisorctl 路径，默认 "supervisorctl"
	UseSudo bool   // 系统级 + 非 root 用户时置 true
}

// command 组装最终命令（按需加 sudo 前缀）
func (c *Ctl) command(args ...string) *exec.Cmd {
	bin := c.BinPath
	if bin == "" {
		bin = "supervisorctl"
	}
	argv := args
	if c.UseSudo {
		argv = append([]string{"-n", bin}, args...)
		bin = "sudo"
	}
	return exec.Command(bin, argv...)
}

// Reread 重新读取配置文件，检测变更。
func (c *Ctl) Reread() error {
	out, err := c.command("reread").CombinedOutput()
	if err != nil {
		return fmt.Errorf("supervisorctl reread 失败: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return nil
}

// Update 应用配置变更（加载新增/变更的 program，移除已删除的）。
func (c *Ctl) Update() error {
	out, err := c.command("update").CombinedOutput()
	if err != nil {
		return fmt.Errorf("supervisorctl update 失败: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return nil
}

// Start 启动指定 program/eventlistener。
func (c *Ctl) Start(name string) error {
	out, err := c.command("start", name).CombinedOutput()
	if err != nil {
		return fmt.Errorf("supervisorctl start %s 失败: %s: %w", name, strings.TrimSpace(string(out)), err)
	}
	return nil
}

// Restart 重启指定 program。
func (c *Ctl) Restart(name string) error {
	out, err := c.command("restart", name).CombinedOutput()
	if err != nil {
		return fmt.Errorf("supervisorctl restart %s 失败: %s: %w", name, strings.TrimSpace(string(out)), err)
	}
	return nil
}

// Status 返回指定 program 的状态文本（如 "RUNNING", "EXITED"）。
func (c *Ctl) Status(name string) (string, error) {
	out, err := c.command("status", name).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("supervisorctl status %s 失败: %s: %w", name, strings.TrimSpace(string(out)), err)
	}
	return strings.TrimSpace(string(out)), nil
}
