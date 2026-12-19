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
	"start":     "[<任务>...] [\"意图\"]   开始工作；不指定任务则取下一个就绪任务（session start）",
	"note":      "\"进展\"   记录当前 session 的进展（session checkpoint）",
	"continue":  "[<任务>...]   接着工作：有当前 session 就继续，否则接续你最近一个打开或暂停的 session（session resume），都没有就开始下一个就绪任务",
	"loop":      "[<M>|<任务>...] [\"目标\"] [--branch B] [--roles impl:2,review] [--agent A] [--model M] [--for 8h | --until 08:00] [--tick 30s] [--once] | status [--json] | stop [--now] | pause | resume | land [--into B]   不需要主管 agent 的团队：合并、补充成员、重启由 wd2law 完成；agent 只做任务阶段，每个进程一个；工作合到 loop/<TM>，直到你 land",
	"want":      "\"<需求>\" [--prio high|normal|low] [--kind K] [--ms M] [--body T | --file F] | list [--status S] [--json] | show <R> | link <R> <任务>... | prio <R> high|normal|low | park <R> [\"原因\"] | drop <R> [\"原因\"] | reopen <R>   需求队列：添加需求；拆成任务后关联；运行中的 loop 接手关联的任务；任务都完成后需求完成",
	"team":      "[<M>|<任务>...] [\"目标\"] [--mode team|router] [--pipeline impl,review,test] [--auto] [--branch B] [--roles impl:2,review] | staff [--roles impl:2,review] [--agent A] [--model M] | add <角色> [--name N] [--task IDs] [--agent A] [--model M] [--host] | assign <任务> <成员> [--stage S] | status [--json] | msg <成员|lead|@all> \"内容\" [--re N] | inbox [--all] [--wait 10m] | next | review <任务> --approve | --changes \"原因\" | merge [<任务>...] [--dry-run] [--no-verify --reason T] | brief <成员> | wake <成员> | join <TM> <成员> | stop <成员> [--keep-worktree] | close [\"总结\"] [--force]   带领一个由多个 agent session 组成的团队：不带动作时开始（或恢复）主管 session；`team staff` 按就绪任务组建成员，主管用自己 agent 的原生 subagent 同一轮并发启动；成员在各自的 worktree 中实现、review、测试任务；主管负责合并",
	"spawn":     "<成员|角色> [--task IDs] [--name N] [--agent A] [--model M]   由你自己 agent 的原生 subagent 启动团队成员（或在该成员的 worktree 开新 session），而不是由 wd2law 在后台启动；输出要交给它的简报",
	"init":      "[--name N] [--type T] [--lang zh|en] [--tz ZONE] [--desc D] [--stack a,b] [--agents claude,codex,...] [--conv key=val]... [--detect] [--json]   初始化项目",
	"context":   "[--json]   开始或继续工作所需的最小上下文",
	"status":    "[--all] [--json]   进度概览",
	"ms":        "add \"<标题>\" [--due D] [--start D] [--owner who] [--budget 2M|$5] [--desc T] | set <M> [--status S] [--title T] [--due D] [--start D] [--owner who] [--budget B] | show <M>   管理里程碑",
	"task":      "add <M> \"<标题>\" [--due D] [--start D] [--owner who] [--assignee a,b] [--reviewer who] [--est 2h] [--budget 2M|$5] [--deps M1-T01|api:M1-T03] [--accept \"...\"]... | set <ID> [--status S] [同上参数] [--note T] | show <ID> | list [--ms M] [--status S] [--member who] | next [--all] | adopt <提交|a..b|--untracked> --ms M \"<标题>\"   管理任务；adopt 为 session 外的提交补建已完成任务（负责人和时间取自提交）",
	"plan":      "import <file|-> [--dry-run] | draft [--since REV|DATE] [--by tag|month] [--json]   import：从 Markdown 大纲批量创建里程碑和任务（见 wd2law skill）；draft：把 git 历史输出成大纲，修改后再导入",
	"session":   "start [<任务>...] [-m 意图] [--steal] | checkpoint -m \"进展\" [--next a;b] [--blocker T] | resume <id> | pause | close [-m 总结] | list [--archived] | show [<id>]   工作会话",
	"done":      "[<任务>] [\"总结\"] [--check 1,2|all] [--no-verify --reason T] [--keep]   验证并完成任务，关闭并归档会话，保存交接（wd2law save），输出清理清单",
	"save":      "[\"备注\"] [--all] [--proj] [--proj-all] [--push] [--no-commit]   写入 handoff.md 并提交 .wd2law/；--all：同时提交仓库里的所有改动；--proj：交接中加入整个项目的进度；--proj-all：对本机注册的每个项目执行 --proj",
	"decide":    "\"<标题>\" [--status proposed|accepted] [--context T] [--decision T] [--consequences T] [--refs a,b] | set <D> [--status S] [--by D] [--title T] | list | rm <D>...   决策记录（ADR）",
	"log":       "[-n 20] [--since D] [--id X] [--kind K] [--json]   事件历史",
	"tokens":    "[sync] | [--by person,agent,model,module,ms,task,session,day,branch,team,role] [--since D] [--until D] [--member who] [--ms M] [--json] | add --in N --out N [--cache-read N] [--cache-write N] [--model M] [--task ID] [--module X] [--agent A]   token 用量统计",
	"report":    "[--format html,svg,md,csv,json,pptx] [--out DIR] [--period weekly|monthly] [--compare] [--since D] [--until D] [--member who] [--ms M] [--summary T | --summary-file F] [--all] [--open] [--commit]   生成进度报告",
	"rules":     "sync   重新渲染 CLAUDE.md / AGENTS.md / GEMINI.md 中的托管块",
	"clean":     "[--days 14] [--dry-run]   归档过期会话，清理本地状态",
	"retro":     "[--since D] [--until D] [--apply] [--json]   复盘一段时间：从实际发生的事（验证、验收标准、证据、提交、超期）提出项目规则；--apply 写入项目规则并同步",
	"install":   "[--agent claude,codex,gemini,cursor,opencode,pi,hermes,dsh,t3,generic] [--project] [--force] [--dry-run] [--verbose] [--hooks] [--git-hooks]   （默认：本机已发现的 agent）",
	"uninstall": "[--agent a,b] [--project] [--git-hooks]   只移除 wd2law 安装的文件和 hooks",
	"hook":      "session-start | pre-compact | stop | post-commit | prepare-commit-msg <file> [source]   由 agent/git hook 调用（install --hooks / --git-hooks）；只输出 agent 需要看到的内容",
	"update":    "[--dry-run] [--version vX.Y.Z] [--self-only | --no-self] [--all] [--json]   升级 wd2law，更新 agent 的安装，再更新本项目的数据和规则块（--all：本机注册的所有项目）",
	"doctor":    "[--fix] [--strict] [--verbose] [--json]   检查数据、规则块、安装和记录质量（L01–L08）",
	"security":  "[--ms M] [--no-secrets] [--no-deps] [--dry-run] [--json]   扫描泄露的密钥（S01–S10）和有漏洞的依赖（V01）；写报告、记事件，每个新发现自动建修复任务",
	"projects":  "[list] | add [DIR...] | scan DIR [--depth N] | remove NAME|PATH... | prune   本机已注册的项目（~/.wd2law/projects.json）",
	"workspace": "init [--name N] [--lang zh|en] | add <目录>... [--name N] | remove <名称|目录>... | list [--json] | show [--json] | loop [M...] [\"目标\"] [--for 8h | --once] [--land] | loop status | loop stop   工作区：把多个仓库放在一起统一查看与推进；loop 为每个仓库驱动一个 loop，有就绪工作时才启动（.wd2law/workspace.yaml）",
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

// dailyHelp is the short form of the daily commands, for the default help.
var dailyHelp = map[string][2]string{
	"":         {"where you are and what is next (wd2law context)", "当前在做什么、下一步（wd2law context）"},
	"start":    {"[task] [\"intent\"]   start working; no task = the next ready one", "[任务] [\"意图\"]   开始工作；不指定任务则取下一个就绪任务"},
	"note":     {"\"progress\"   record progress", "\"进展\"   记录进展"},
	"done":     {"[\"summary\"]   verify and finish the current task, then save", "[\"总结\"]   验证并完成当前任务，然后自动 save"},
	"continue": {"[task]   pick work back up: the current session, your latest open or paused one, or the next ready task", "[任务]   接着工作：当前 session、你最近打开或暂停的 session，或下一个就绪任务"},
	"save":     {"[\"note\"] [--all] [--proj]   write the handoff and commit it; --all: every change too; --proj: whole-project progress", "[\"备注\"] [--all] [--proj]   写交接并提交；--all：连同所有改动；--proj：含整个项目的进度"},
	"status":   {"progress overview", "进度概览"},
	"clean":    {"archive closed and stale sessions, remove temp files", "归档已关闭和过期的会话，删除临时文件"},
	"team":     {"[M|task] [\"goal\"]   lead a team: this session becomes the lead; `team staff` builds the members the ready tasks need and your own agent's native subagents start them all in the same turn; members (impl, review, test…) work in their own worktrees", "[M|任务] [\"目标\"]   带领团队：本 session 成为主管；`team staff` 按就绪任务组建成员，由你自己 agent 的原生 subagent 同一轮并发启动；成员（实现、review、测试…）在各自的 worktree 中工作"},
	"spawn":    {"<member|role>   have your own agent's native subagent start a team member (or a new session) instead of wd2law", "<成员|角色>   由你自己 agent 的原生 subagent 启动团队成员（或新 session），而不是由 wd2law"},
	"loop":     {"[M|task] [\"goal\"] [--for 8h]   run a team with no lead agent: wd2law merges, staffs roles and restarts agents; work lands on loop/<TM> until `loop land`", "[M|任务] [\"目标\"] [--for 8h]   不需要主管 agent 的团队：由 wd2law 合并、补充角色、重启 agent；工作合到 loop/<TM>，`loop land` 后进入主分支"},
	"want":     {"\"requirement\" [--prio high]   add a requirement to the queue; `want link R1 <tasks>` after splitting it; `want list`", "\"需求\" [--prio high]   把需求加入队列；拆成任务后 `want link R1 <任务>`；`want list` 查看"},
	"load":     {"[--agent claude,codex,dsh]   after switching agent or account: add every registered project to Claude environments, Codex projects and DeepSeek Harness workspaces", "[--agent claude,codex,dsh]   切换 agent 或账号后：把所有已注册项目加入 Claude 的 environment、Codex 的 project、DeepSeek Harness 的工作区"},
}

func printUsage(w io.Writer, zh, all bool) {
	if !all {
		if zh {
			fmt.Fprintln(w, "wd2law — 面向 AI 编程 agent 的项目管理工具。日常命令（全部命令和参数见 wd2law help all）：")
		} else {
			fmt.Fprintln(w, "wd2law — project management for AI coding agents. Daily commands (every command and flag: wd2law help all):")
		}
		for _, name := range append([]string{""}, daily...) {
			h := dailyHelp[name]
			d := h[0]
			if zh {
				d = h[1]
			}
			fmt.Fprintf(w, "  %-15s %s\n", strings.TrimSpace("wd2law "+name), d)
		}
		if zh {
			fmt.Fprintln(w, "\n以上只是常用命令。运行 wd2law help all 查看全部命令（里程碑、任务、计划、决策、报告、安装等）及其参数；wd2law <命令> -h 查看单个命令。")
		} else {
			fmt.Fprintln(w, "\nThese are only the daily commands. Run wd2law help all for every command (milestones, tasks, plans, decisions, reports, install…) and its flags; wd2law <command> -h for one command.")
		}
		return
	}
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
