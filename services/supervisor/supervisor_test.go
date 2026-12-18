package supervisor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProgram_Render(t *testing.T) {
	p := &Program{
		Name:           "szdt",
		Command:        "/opt/szdt/jsb_szdt -p 8088 -e production",
		Directory:      "/opt/szdt",
		User:           "jiaoyu",
		Autostart:      true,
		Autorestart:    true,
		StartSecs:      3,
		StopWaitSecs:   10,
		RedirectStderr: true,
		StdoutLogFile:  "/data/www-file/szdt/storage/logs/run/supervisor.log",
		Environment:    map[string]string{"GIN_MODE": "release"},
	}
	out := p.Render()
	checks := []string{
		"[program:szdt]",
		"command=/opt/szdt/jsb_szdt -p 8088 -e production",
		"directory=/opt/szdt",
		"user=jiaoyu",
		"autostart=true",
		"autorestart=true",
		"startsecs=3",
		"startretries=3", // ApplyDefaults 补默认
		"stopwaitsecs=10",
		"redirect_stderr=true",
		`stdout_logfile=/data/www-file/szdt/storage/logs/run/supervisor.log`,
		`environment=GIN_MODE="release"`,
	}
	for _, want := range checks {
		if !strings.Contains(out, want) {
			t.Errorf("Render 缺少 %q\n--- 输出 ---\n%s", want, out)
		}
	}
}

func TestEventListener_Render(t *testing.T) {
	e := &EventListener{
		Name:        "szdt-notify",
		Command:     "/opt/szdt/jsb_szdt -cmd event-listener",
		Directory:   "/opt/szdt",
		Events:      []string{"PROCESS_STATE_RUNNING", "PROCESS_STATE_EXITED"},
		User:        "jiaoyu",
		Autorestart: true,
		StartSecs:   0,
		Priority:    -1,
	}
	out := e.Render()
	checks := []string{
		"[eventlistener:szdt-notify]",
		"command=/opt/szdt/jsb_szdt -cmd event-listener",
		"directory=/opt/szdt",
		"events=PROCESS_STATE_RUNNING,PROCESS_STATE_EXITED",
		"user=jiaoyu",
		"autorestart=true",
		"buffer_size=10", // ApplyDefaults 补齐
		"startsecs=0",
		"priority=-1",
	}
	for _, want := range checks {
		if !strings.Contains(out, want) {
			t.Errorf("Render 缺少 %q\n--- 输出 ---\n%s", want, out)
		}
	}
}

func TestConfig_WriteToFile(t *testing.T) {
	c := &Config{
		EventListeners: []*EventListener{{
			Name:    "notify",
			Command: "/bin/app -cmd event-listener",
			Events:  []string{"PROCESS_STATE_RUNNING"},
		}},
		Programs: []*Program{{
			Name:    "app",
			Command: "/bin/app -e production",
		}},
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "app.conf")
	if err := c.WriteToFile(path); err != nil {
		t.Fatalf("WriteToFile 失败: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取产物失败: %v", err)
	}
	s := string(data)
	// eventlistener 应在 program 之前（先启动捕获状态）
	if idxEL, idxP := strings.Index(s, "[eventlistener:"), strings.Index(s, "[program:"); idxEL == -1 || idxP == -1 || idxEL > idxP {
		t.Errorf("eventlistener 应排在 program 之前\n--- 输出 ---\n%s", s)
	}
}

// ProcessStateRunning 等常量在 event 子包，此处用字面量断言（避免循环导入）
