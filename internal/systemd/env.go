package systemd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ParseSavedReadyCheck reads readiness check metadata stored in servctl unit header comments.
func ParseSavedReadyCheck(data []byte) ReadyCheck {
	var rc ReadyCheck
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "#") {
			if strings.HasPrefix(strings.TrimSpace(line), "[") {
				break
			}
			continue
		}
		if v, ok := strings.CutPrefix(line, "# servctl-health-url="); ok {
			rc.HealthURL = strings.TrimSpace(v)
		} else if v, ok := strings.CutPrefix(line, "# servctl-wait-port="); ok {
			if port, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && port > 0 {
				rc.WaitPort = port
			}
		} else if v, ok := strings.CutPrefix(line, "# servctl-ready-timeout="); ok {
			if dur, err := time.ParseDuration(strings.TrimSpace(v)); err == nil && dur > 0 {
				rc.Timeout = dur
			}
		}
	}
	if rc.Enabled() && rc.Timeout == 0 {
		rc.Timeout = 15 * time.Second
	}
	return rc
}

// ParseMemoryMax extracts MemoryMax= from a systemd unit file if configured.
func ParseMemoryMax(data []byte) string {
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(trimmed, "MemoryMax="); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// Env lists, sets, or unsets Environment= entries on a servctl-managed unit file without
// requiring the user to re-specify all `install --replace` flags.
func (m *Manager) Env(ctx context.Context, op, name string, items []string) error {
	path, err := m.managedPath(name)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	lines := strings.Split(string(raw), "\n")
	if op == "list" {
		found := 0
		for _, line := range lines {
			if v, ok := strings.CutPrefix(strings.TrimSpace(line), "Environment="); ok {
				unq, uerr := strconv.Unquote(v)
				if uerr == nil {
					v = unq
				}
				fmt.Fprintln(m.Out, v)
				found++
			}
		}
		if found == 0 {
			fmt.Fprintln(m.Out, "未配置内联环境变量。")
		}
		return nil
	}

	updates := map[string]string{}
	remove := map[string]bool{}
	var order []string
	switch op {
	case "set":
		if len(items) == 0 {
			return fmt.Errorf("用法: servctl env set <服务名> KEY=VALUE [KEY2=VALUE2 ...]")
		}
		for _, entry := range items {
			k, _, ok := strings.Cut(entry, "=")
			if !ok || !envKey.MatchString(k) {
				return fmt.Errorf("无效环境变量 %q：必须为 KEY=VALUE 格式", entry)
			}
			if _, exists := updates[k]; !exists {
				order = append(order, k)
			}
			updates[k] = entry
		}
	case "unset":
		if len(items) == 0 {
			return fmt.Errorf("用法: servctl env unset <服务名> KEY [KEY2 ...]")
		}
		for _, k := range items {
			if !envKey.MatchString(k) {
				return fmt.Errorf("无效环境变量名 %q", k)
			}
			remove[k] = true
		}
	default:
		return fmt.Errorf("未知 env 操作 %q，支持: list, set, unset", op)
	}

	seen := map[string]bool{}
	var outLines []string
	insertIdx := -1
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(trimmed, "Environment="); ok {
			unq, uerr := strconv.Unquote(v)
			if uerr != nil {
				unq = v
			}
			k, _, _ := strings.Cut(unq, "=")
			if remove[k] {
				continue
			}
			if newEntry, ok := updates[k]; ok {
				outLines = append(outLines, fmt.Sprintf("Environment=%s", quoteWord(newEntry)))
				seen[k] = true
				continue
			}
		}
		if strings.HasPrefix(trimmed, "ExecStart=") && insertIdx < 0 {
			insertIdx = len(outLines)
		}
		outLines = append(outLines, line)
	}

	var toInsert []string
	for _, k := range order {
		if !seen[k] {
			toInsert = append(toInsert, fmt.Sprintf("Environment=%s", quoteWord(updates[k])))
		}
	}
	if len(toInsert) > 0 {
		if insertIdx < 0 {
			outLines = append(outLines, toInsert...)
		} else {
			merged := make([]string, 0, len(outLines)+len(toInsert))
			merged = append(merged, outLines[:insertIdx]...)
			merged = append(merged, toInsert...)
			merged = append(merged, outLines[insertIdx:]...)
			outLines = merged
		}
	}

	newData := []byte(strings.Join(outLines, "\n"))
	stage, err := os.MkdirTemp(m.UnitDir, ".servctl-env-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	stagedPath := filepath.Join(stage, name+".service")
	if err := os.WriteFile(stagedPath, newData, 0o644); err != nil {
		return err
	}
	if _, err := m.Runner.Output(ctx, "systemd-analyze", "verify", stagedPath); err != nil {
		return fmt.Errorf("服务配置校验失败: %w", err)
	}
	if err := os.Rename(stagedPath, path); err != nil {
		return fmt.Errorf("原子更新服务文件失败: %w", err)
	}
	if _, err := m.Runner.Output(ctx, "systemctl", "daemon-reload"); err != nil {
		return err
	}

	unit := name + ".service"
	stateOut, err := m.Runner.Output(ctx, "systemctl", "show", "--property=ActiveState", "--value", unit)
	if err == nil && strings.TrimSpace(string(stateOut)) == "active" {
		if _, err := m.Runner.Output(ctx, "systemctl", "restart", unit); err != nil {
			m.diagnostics(unit)
			return err
		}
		if saved := ParseSavedReadyCheck(newData); saved.Enabled() {
			if err := m.waitReady(ctx, saved); err != nil {
				m.diagnostics(unit)
				return err
			}
		}
		fmt.Fprintf(m.Out, "%s: 环境变量已更新并重启生效\n", name)
		return nil
	}
	fmt.Fprintf(m.Out, "%s: 环境变量已更新（服务当前未运行，下次启动生效）\n", name)
	return nil
}
