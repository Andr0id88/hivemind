package shellcmd

import "testing"

func TestCodexExit(t *testing.T) {
	for _, c := range []struct {
		tool, out  string
		exit       int
		failed, ok bool
	}{
		{"exec_command", "Chunk ID: 1\nWall time: 2s\nProcess exited with code 2\nOutput:\nx", 2, true, true},
		{"exec_command", "Process exited with code 0\nOutput:\n{\"exit_code\": 9}", 0, false, true},
		{"exec_command", "Process running with session ID 3\nOutput:\n{\"exit_code\": 9}", 0, false, false},
		{"exec_command", "exec_command failed: CreateProcess { message: \"x\" }", -1, true, true},
		{"exec", "Script completed\n{\"exit_code\":0}\n{\"exit_code\":3}", 3, true, true},
		{"exec", "Script failed\nboom", -1, true, true},
		{"exec", "Script running with cell ID 12\nWall time 10.0 seconds", 0, false, false},
		{"exec", "Success. Updated the following files", 0, false, false},
	} {
		e, f, ok := CodexExit(c.tool, c.out)
		if e != c.exit || f != c.failed || ok != c.ok {
			t.Errorf("CodexExit(%s, %q) = %d %v %v", c.tool, c.out, e, f, ok)
		}
	}
	if id, ok := Running("Script running with cell ID 12\nWall"); !ok || id != "12" {
		t.Errorf("running = %q", id)
	}
	if Text([]string{"bash", "-lc", "ls -la"}) != "ls -la" || Text([]string{"git", "status"}) != "git status" {
		t.Error("Text")
	}
}

func TestScript(t *testing.T) {
	src := "const a = text(await tools.exec_command({cmd:\"sudo dnf install x\", workdir: '/repo/sub'}));\n" +
		"const b = await tools.exec_command({ cmd: 'git push --force', yield_time_ms: 1000 });\n" +
		"const c = await tools.exec_command({cmd: `ls -la`});\n" +
		"console.log(JSON.stringify({a, b}))"
	got := Script(src)
	if len(got) != 3 || got[0].Text != "sudo dnf install x" || got[0].Workdir != "/repo/sub" || got[1].Text != "git push --force" || got[2].Text != "ls -la" {
		t.Errorf("= %+v", got)
	}
	if len(Script("const x = 1 + 2; console.log(x)")) != 0 {
		t.Error("a script with no command")
	}
}

func TestPatchAndAbs(t *testing.T) {
	body := "apply_patch <<'EOF'\n*** Begin Patch\n*** Update File: a.go\n*** End Patch\nEOF"
	if _, dir, ok := Patch("cd sub && "+body, "/repo"); !ok || dir != "/repo/sub" {
		t.Errorf("cd: %q %v", dir, ok)
	}
	if _, dir, ok := Patch(body, "/repo"); !ok || dir != "/repo" {
		t.Errorf("plain: %q %v", dir, ok)
	}
	if _, _, ok := Patch("grep apply_patch notes.md", "/repo"); ok {
		t.Error("a command naming apply_patch is no patch")
	}
	if got := Abs("../vault/x.md", "/repo"); got != "/vault/x.md" {
		t.Errorf("Abs = %q", got)
	}
	if got := Abs("./x.md", "/repo/"); got != "/repo/x.md" {
		t.Errorf("Abs = %q", got)
	}
}
