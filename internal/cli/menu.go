package cli

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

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
		fmt.Fprintln(a.Out)
		fmt.Fprintf(a.Out, "%s %s  %s  %s\n",
			p.Paint("servctl", p.Accent),
			p.Paint(a.Version, p.Dim),
			p.Paint("·", p.Dim),
			p.Paint(host, p.Dim),
		)
		fmt.Fprintln(a.Out, p.Rule(76))
		fmt.Fprintf(a.Out, "  %s 服务列表\n", p.Paint("1.", p.Accent))
		fmt.Fprintf(a.Out, "  %s 注册新服务\n", p.Paint("2.", p.Accent))
		fmt.Fprintf(a.Out, "  %s 启动与重启\n", p.Paint("3.", p.Accent))
		fmt.Fprintf(a.Out, "  %s 查看日志\n", p.Paint("4.", p.Accent))
		fmt.Fprintf(a.Out, "  %s 卸载服务\n", p.Paint("5.", p.Accent))
		fmt.Fprintf(a.Out, "  %s 检查更新\n", p.Paint("6.", p.Accent))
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
			name, ok := readLine("  服务名：")
			if ok && name != "" {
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
			name, ok := readLine("  服务名：")
			if ok && name != "" {
				err = a.run(ctx, []string{"logs", name, "-n", "50"})
			}
		case "5":
			name, ok := readLine("  要卸载的服务名：")
			if ok && name != "" {
				confirm, ok2 := readLine(fmt.Sprintf("  确认卸载 %s？[y/N]：", name))
				if ok2 && strings.EqualFold(confirm, "y") {
					err = a.run(ctx, []string{"uninstall", name})
				}
			}
		case "6":
			err = a.run(ctx, []string{"update"})
		default:
			fmt.Fprintln(a.Out, p.Paint("无效选项，请输入 0~6。", p.Warn))
		}
		if err != nil {
			fmt.Fprintf(a.Err, "%s %v\n", p.Paint("× 错误:", p.Err), err)
		}
	}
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
