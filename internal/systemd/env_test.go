package systemd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSavedReadyCheckMemoryQuotaAndEnv(t *testing.T) {
	raw := Marker +
		"# servctl-health-url=http://127.0.0.1:8200/health\n" +
		"# servctl-wait-port=8200\n" +
		"# servctl-ready-timeout=20s\n" +
		"[Unit]\nDescription=test\n\n[Service]\nType=exec\n" +
		"Environment=\"PORT=8200\"\n" +
		"ExecStart=:\"/opt/app\"\n" +
		"MemoryMax=256M\n"

	rc := ParseSavedReadyCheck([]byte(raw))
	if rc.HealthURL != "http://127.0.0.1:8200/health" || rc.WaitPort != 8200 || rc.Timeout != 20*time.Second {
		t.Fatalf("unexpected parsed ReadyCheck: %+v", rc)
	}
	if got := ParseMemoryMax([]byte(raw)); got != "256M" {
		t.Fatalf("ParseMemoryMax = %q, want 256M", got)
	}

	m, r := testManager(t)
	var out bytes.Buffer
	m.Out = &out
	unitPath := filepath.Join(m.UnitDir, "myapp.service")
	if err := os.WriteFile(unitPath, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	// List should display MemoryCurrent/MemoryMax when MemoryMax is configured
	r.states = map[string]string{
		"myapp.service": "ActiveState=active\nUnitFileState=enabled\nMainPID=100\nNRestarts=0\nUser=ubuntu\nMemoryCurrent=71303168\n",
	}
	if err := m.List(context.Background(), ListOptions{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "68.0MiB/256M") {
		t.Fatalf("expected 68.0MiB/256M in list output:\n%s", out.String())
	}

	// Env list / set / unset
	out.Reset()
	if err := m.Env(context.Background(), "list", "myapp", nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "PORT=8200") {
		t.Fatalf("expected PORT=8200 in env list, got %q", out.String())
	}

	out.Reset()
	if err := m.Env(context.Background(), "set", "myapp", []string{"PORT=9000", "GIN_MODE=release"}); err != nil {
		t.Fatal(err)
	}
	updated, err := os.ReadFile(unitPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updated), `Environment="PORT=9000"`) || !strings.Contains(string(updated), `Environment="GIN_MODE=release"`) {
		t.Fatalf("env set did not update unit file:\n%s", string(updated))
	}

	out.Reset()
	if err := m.Env(context.Background(), "unset", "myapp", []string{"GIN_MODE"}); err != nil {
		t.Fatal(err)
	}
	updated, _ = os.ReadFile(unitPath)
	if strings.Contains(string(updated), "GIN_MODE") {
		t.Fatalf("env unset did not remove GIN_MODE:\n%s", string(updated))
	}
}
