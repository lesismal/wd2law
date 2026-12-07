package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/lesismal/wd2law/internal/store"
)

// usageZh holds the Simplified Chinese help line of each command. Syntax is
// identical to the English usage; only descriptions are translated.
var usageZh = map[string]string{
	"init":      "[--name N] [--type T] [--lang zh|en] [--tz ZONE] [--desc D] [--stack a,b] [--agents claude,codex,...] [--conv key=val]... [--detect] [--json]   初始化项目",
	"context":   "[--json]   开始或继续工作所需的最小上下文",
	"status":    "[--all] [--json]   进度概览",
	"ms":        "add \"<标题>\" [--due D] [--start D] [--owner who] [--budget 2M|$5] [--desc T] | set <M> [--status S] [--title T] [--due D] [--start D] [--owner who] [--budget B] | show <M>   管理里程碑",
	"task":      "add <M> \"<标题>\" [--due D] [--start D] [--owner who] [--assignee a,b] [--reviewer who] [--est 2h] [--budget 2M|$5] [--deps M1-T01] [--accept \"...\"]... | set <ID> [--status S] [同上参数] [--note T] | show <ID> | list [--ms M] [--status S] [--member who] | next [--all] | adopt <提交|a..b|--untracked> --ms M \"<标题>\"   管理任务；adopt 为 session 外的提交补建已完成任务（负责人和时间取自提交）",
	"plan":      "import <file|-> [--dry-run] | draft [--since REV|DATE] [--by tag|month] [--json]   import：从 Markdown 大纲批量创建里程碑和任务（见 wd2law skill）；draft：把 git 历史输出成大纲，修改后再导入",
	"session":   "start [<任务>...] [-m 意图] [--steal] | checkpoint -m \"进展\" [--next a;b] [--blocker T] | resume <id> | pause | close [-m 总结] | list [--archived] | show [<id>]   工作会话",
	"done":      "[<任务>] [-m 总结] [--check 1,2|all] [--no-verify --reason T] [--keep]   验证并完成任务，关闭并归档会话，输出清理清单",
	"save":      "[-m 备注] [--code] [--push] [--no-commit]   写入 handoff.md 并提交 .wd2law/",
	"decide":    "\"<标题>\" [--status proposed|accepted] [--context T] [--decision T] [--consequences T] [--refs a,b] | set <D> [--status S] [--by D] [--title T] | list   决策记录（ADR）",
	"log":       "[-n 20] [--since D] [--id X] [--kind K] [--json]   事件历史",
	"tokens":    "[sync] | [--by person,agent,model,module,ms,task,session,day,branch] [--since D] [--until D] [--member who] [--ms M] [--json] | add --in N --out N [--cache-read N] [--cache-write N] [--model M] [--task ID] [--module X] [--agent A]   token 用量统计",
	"report":    "[--format html,svg,md,csv,json] [--out DIR] [--since D] [--until D] [--member who] [--ms M] [--summary T | --summary-file F] [--all] [--open] [--commit]   生成进度报告",
	"rules":     "sync   重新渲染 CLAUDE.md / AGENTS.md / GEMINI.md 中的托管块",
	"clean":     "[--days 14] [--dry-run]   归档过期会话，清理本地状态",
	"install":   "[--agent claude,codex,gemini,cursor,opencode,pi,hermes,dsh,generic] [--project] [--force] [--dry-run] [--hooks] [--git-hooks]   （默认：本机已发现的 agent）",
	"uninstall": "[--agent a,b] [--project] [--git-hooks]   只移除 wd2law 安装的文件和 hooks",
	"hook":      "session-start | pre-compact | stop | post-commit | prepare-commit-msg <file> [source]   由 agent/git hook 调用（install --hooks / --git-hooks）；只输出 agent 需要看到的内容",
	"doctor":    "[--fix] [--strict] [--json]   检查数据、规则块、安装和记录质量（L01–L07）",
	"security":  "[--ms M] [--no-secrets] [--no-deps] [--dry-run] [--json]   扫描泄露的密钥（S01–S10）和有漏洞的依赖（V01）；写报告、记事件，每个新发现自动建修复任务",
	"projects":  "[list] | add [DIR...] | scan DIR [--depth N] | remove NAME|PATH... | prune   本机已注册的项目（~/.wd2law/projects.json）",
}

// helpZh decides whether help is shown in Simplified Chinese:
// --lang flag, then $WD2LAW_LANG, then the current project's language,
// then the locale ($LC_ALL, $LC_MESSAGES, $LANG).
func helpZh(args Args) bool {
	if v := args.Str("lang"); v != "" {
		return isZh(v)
	}
	if v := os.Getenv("WD2LAW_LANG"); v != "" {
		return isZh(v)
	}
	dir := args.Str("dir")
	if dir == "" {
		dir, _ = os.Getwd()
	}
	if root, err := store.Find(dir); err == nil {
		if s, err := store.OpenRoot(root, store.Identity{}); err == nil && s.Project.Language != "" {
			return s.Project.Language == "zh"
		}
	}
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			return isZh(v)
		}
	}
	return false
}

// isZh matches zh, zh-CN, zh_CN.UTF-8, zh-Hans… but not Traditional locales.
func isZh(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	if v != "zh" && !strings.HasPrefix(v, "zh-") && !strings.HasPrefix(v, "zh_") && !strings.HasPrefix(v, "zh.") {
		return false
	}
	for _, t := range []string{"tw", "hk", "mo", "hant"} {
		if strings.Contains(v, "_"+t) || strings.Contains(v, "-"+t) {
			return false
		}
	}
	return true
}

func usageOf(c command, zh bool) string {
	if zh {
		if u, ok := usageZh[c.name]; ok {
			return u
		}
	}
	return c.usage
}

func printUsage(w io.Writer, zh bool) {
	if zh {
		fmt.Fprintln(w, "wd2law — 面向 AI 编程 agent 的项目管理工具。用法：wd2law <命令> [参数] [--选项]")
		fmt.Fprintln(w, "全局选项：-C <目录>  --agent <名称>  --json  --lang zh|en（帮助语言）")
	} else {
		fmt.Fprintln(w, "wd2law — project management for AI coding agents. Usage: wd2law <command> [args] [--flags]")
		fmt.Fprintln(w, "global flags: -C <dir>  --agent <name>  --json  --lang zh|en (help language)")
	}
	for _, name := range order {
		for _, c := range commands {
			if c.name == name {
				fmt.Fprintf(w, "  %-10s %s\n", c.name, usageOf(c, zh))
			}
		}
	}
}
