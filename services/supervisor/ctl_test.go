package supervisor

import (
	"testing"
)

// TestCtl_command 验证 supervisorctl 命令组装：
//   - UseSudo=false：直接 supervisorctl + 参数
//   - UseSudo=true ：sudo -n supervisorctl + 参数（-n 非交互，避免卡在密码提示）
func TestCtl_command(t *testing.T) {
	// 不带 sudo
	c := &Ctl{BinPath: "/usr/bin/supervisorctl"}
	cmd := c.command("reread")
	// exec.Cmd.Args[0] 是可执行文件路径，其后为参数
	if cmd.Args[0] != "/usr/bin/supervisorctl" {
		t.Errorf("非 sudo 模式 Args[0] got %q want /usr/bin/supervisorctl", cmd.Args[0])
	}
	if got := cmd.Args[1:]; len(got) != 1 || got[0] != "reread" {
		t.Errorf("非 sudo 模式参数 got %v want [reread]", got)
	}

	// 带 sudo
	c = &Ctl{BinPath: "supervisorctl", UseSudo: true}
	cmd = c.command("restart", "szdt")
	want := []string{"sudo", "-n", "supervisorctl", "restart", "szdt"}
	if len(cmd.Args) != len(want) {
		t.Fatalf("sudo 模式参数个数 got %d want %d: %v", len(cmd.Args), len(want), cmd.Args)
	}
	for i, w := range want {
		if cmd.Args[i] != w {
			t.Errorf("sudo 模式 Args[%d] got %q want %q (full=%v)", i, cmd.Args[i], w, cmd.Args)
		}
	}
}

// TestCtl_command_BinPathDefault 验证 BinPath 为空时默认 supervisorctl。
func TestCtl_command_BinPathDefault(t *testing.T) {
	c := &Ctl{}
	cmd := c.command("status", "szdt")
	if cmd.Args[0] != "supervisorctl" {
		t.Errorf("默认 BinPath got %q want supervisorctl", cmd.Args[0])
	}
	if cmd.Args[1] != "status" || cmd.Args[2] != "szdt" {
		t.Errorf("参数 got %v want [status szdt]", cmd.Args[1:])
	}
}
