package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/9star-academy/servctl/internal/systemd"
	"github.com/9star-academy/servctl/internal/ui"
)

func (a *App) runInteractiveMenu(ctx context.Context) error {
	scanner := bufio.NewScanner(a.In)
	readLine := func(prompt string) (string, bool) {
		fmt.Fprint(a.Out, prompt)
		if !scanner.Scan() {
			return "", false
		}
		return strings.TrimSpace(scanner.Text()), true
	}

	p := ui.ForWriter(a.Out)
	host, _ := os.Hostname()
	if host == "" {
		host = "localhost"
	}

	for {
		services := a.snapshotServices(ctx)
		running, failed := 0, 0
		failedName := ""
		for _, s := range services {
			switch s.State {
			case "active":
				running++
			case "failed":
				failed++
				if failedName == "" {
					failedName = s.Name
				}
			}
		}

		fmt.Fprintln(a.Out)
		fmt.Fprintf(a.Out, "%s %s  %s  %s  %s  %s / %s\n",
			p.Paint("servctl", p.Accent),
			p.Paint(a.Version, p.Dim),
			p.Paint("·", p.Dim),
			p.Paint(host, p.Dim),
			p.Paint("·", p.Dim),
			p.Paint(fmt.Sprintf("%d 运行", running), p.OK),
			p.Paint(fmt.Sprintf("%d 失败", failed), p.Err),
		)
		fmt.Fprintln(a.Out, p.Rule(76))
		listHint := ""
		if failedName != "" {
			listHint = "   " + p.Paint(failedName+" 异常", p.Err)
		}
		fmt.Fprintf(a.Out, "  %s 服务列表%s\n", p.Paint("1.", p.Accent), listHint)
		fmt.Fprintf(a.Out, "  %s 注册新服务\n", p.Paint("2.", p.Accent))
		fmt.Fprintf(a.Out, "  %s 启动与重启\n", p.Paint("3.", p.Accent))
		fmt.Fprintf(a.Out, "  %s 查看日志\n", p.Paint("4.", p.Accent))
		fmt.Fprintf(a.Out, "  %s 管理环境变量\n", p.Paint("5.", p.Accent))
		fmt.Fprintf(a.Out, "  %s 卸载服务\n", p.Paint("6.", p.Accent))
		fmt.Fprintf(a.Out, "  %s 检查更新\n", p.Paint("7.", p.Accent))
		fmt.Fprintf(a.Out, "  %s\n", p.Paint("0. 退出", p.Dim))
		fmt.Fprintln(a.Out, p.Rule(76))
		fmt.Fprintln(a.Out, p.Paint("输入数字并按 Enter 确认，0 退出。", p.Dim))

		choice, ok := readLine(p.Paint("请选择：", p.Accent))
		if !ok || choice == "0" || choice == "q" || choice == "quit" {
			return nil
		}

		var err error
		switch choice {
		case "1":
			err = a.run(ctx, []string{"list"})
		case "2":
			err = a.menuInstall(ctx, readLine)
		case "3":
			if name, ok := a.pickService(services, "操作", readLine); ok {
				act, ok2 := readLine("  操作 [1] restart  [2] start  [3] stop  [4] status：")
				if ok2 {
					verb := "restart"
					switch act {
					case "2":
						verb = "start"
					case "3":
						verb = "stop"
					case "4":
						verb = "status"
					}
					err = a.run(ctx, []string{verb, name})
				}
			}
		case "4":
			if name, ok := a.pickService(services, "查看日志", readLine); ok {
				err = a.run(ctx, []string{"logs", name, "-n", "50"})
			}
		case "5":
			if name, ok := a.pickService(services, "管理环境变量", readLine); ok {
				err = a.menuEnv(ctx, name, readLine)
			}
		case "6":
			if name, ok := a.pickService(services, "卸载", readLine); ok {
				confirm, ok2 := readLine(fmt.Sprintf("  确认卸载 %s？[y/N]：", name))
				if ok2 && strings.EqualFold(confirm, "y") {
					err = a.run(ctx, []string{"uninstall", name})
				}
			}
		case "7":
			err = a.run(ctx, []string{"update"})
		default:
			fmt.Fprintln(a.Out, p.Paint("无效选项，请输入 0~7。", p.Warn))
		}
		if err != nil {
			fmt.Fprintf(a.Err, "%s %v\n", p.Paint("× 错误:", p.Err), err)
		}
	}
}

func (a *App) snapshotServices(ctx context.Context) []systemd.ServiceSummary {
	mgr, ok := a.Backend.(*systemd.Manager)
	if !ok {
		return nil
	}
	var buf bytes.Buffer
	copyMgr := *mgr
	copyMgr.Out = &buf
	if err := copyMgr.List(ctx, systemd.ListOptions{JSON: true}); err != nil {
		return nil
	}
	var list []systemd.ServiceSummary
	_ = json.Unmarshal(buf.Bytes(), &list)
	return list
}

func (a *App) pickService(services []systemd.ServiceSummary, action string, readLine func(string) (string, bool)) (string, bool) {
	p := ui.ForWriter(a.Out)
	if len(services) == 0 {
		raw, ok := readLine("  服务名：")
		return raw, ok && raw != ""
	}
	fmt.Fprintf(a.Out, "\n选择要%s的服务：\n", action)
	for i, s := range services {
		st := p.Paint(s.State, p.Dim)
		if s.State == "active" {
			st = p.Paint(s.State, p.OK)
		} else if s.State == "failed" {
			st = p.Paint(s.State, p.Err)
		}
		fmt.Fprintf(a.Out, "  %s %-20s %s\n", p.Paint(fmt.Sprintf("%d.", i+1), p.Accent), s.Name, st)
	}
	raw, ok := readLine(p.Paint("输入编号或服务名（0 返回）：", p.Accent))
	if !ok || raw == "" || raw == "0" {
		return "", false
	}
	if idx, err := strconv.Atoi(raw); err == nil && idx >= 1 && idx <= len(services) {
		return services[idx-1].Name, true
	}
	return raw, true
}

func (a *App) menuEnv(ctx context.Context, name string, readLine func(string) (string, bool)) error {
	p := ui.ForWriter(a.Out)
	_ = a.run(ctx, []string{"env", "list", name})
	fmt.Fprintf(a.Out, "\n  %s 设置变量 (KEY=VALUE)\n  %s 删除变量 (KEY)\n  %s\n",
		p.Paint("1.", p.Accent), p.Paint("2.", p.Accent), p.Paint("0. 返回", p.Dim))
	sub, ok := readLine(p.Paint("请选择：", p.Accent))
	if !ok || sub == "" || sub == "0" {
		return nil
	}
	switch sub {
	case "1":
		kv, ok := readLine("  输入 KEY=VALUE：")
		if ok && kv != "" {
			return a.run(ctx, []string{"env", "set", name, kv})
		}
	case "2":
		k, ok := readLine("  输入变量名 KEY：")
		if ok && k != "" {
			return a.run(ctx, []string{"env", "unset", name, k})
		}
	}
	return nil
}

func (a *App) menuInstall(ctx context.Context, readLine func(string) (string, bool)) error {
	name, ok := readLine("  服务名（如 myapp）：")
	if !ok || name == "" {
		return nil
	}
	execPath, ok := readLine("  可执行文件路径：")
	if !ok || execPath == "" {
		return nil
	}
	user, ok := readLine("  运行用户（如 ubuntu）：")
	if !ok || user == "" {
		return nil
	}
	args := []string{"install", name, "--exec", execPath, "--user", user}
	if wd, ok := readLine("  工作目录（回车默认当前目录）："); ok && wd != "" {
		args = append(args, "--workdir", wd)
	}
	if mem, ok := readLine("  内存上限（如 512M，回车跳过）："); ok && mem != "" {
		args = append(args, "--memory-max", mem)
	}
	if health, ok := readLine("  健康检查 URL（回车跳过）："); ok && health != "" {
		args = append(args, "--health-url", health)
	}
	return a.run(ctx, args)
}
