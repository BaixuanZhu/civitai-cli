# bootstrap 守卫覆盖 Go 构建缓存等易失目录

## Goal

平移 jvm `e76de34` 修复：把启动自举的位置守卫从「仅查系统 Temp」扩展为易失根集合（Temp / GOTMPDIR / GOCACHE 三来源 / 默认 `{UserCacheDir}\go-build`），堵住 `go run` 热缓存把构建缓存路径写进用户 PATH 的漏洞（Go 1.27 热缓存直接执行 `{UserCacheDir}\go-build\<2hex>\<hash>-d\` 下的二进制，不在 Temp 下，现守卫漏判）。

## Requirements

### 守卫核心（internal/app/bootstrap.go）

- 易失根集合 = 系统 Temp + GOTMPDIR + GOCACHE + 默认 `{os.UserCacheDir()}\go-build`；`GOCACHE=off`（大小写不敏感）跳过；空值跳过；相对路径经 `filepath.Abs` 展开（失败跳过）
- GOCACHE / GOTMPDIR 取值优先级与 Go `cfg.Getenv` 一致：环境变量（非空）> go env 文件 > 默认值（`go run` 子进程里 `GOCACHE` 环境变量为空，只读 env 会漏判）
- go env 文件：`GOENV` 非空且非 `off` 用其值，否则 `{os.UserConfigDir()}\go\env`；`KEY=VALUE` 行、key 以 A-Z 开头、重复键末次生效、值原样、CRLF 容错；文件缺失/不可读静默跳过
- 路径比较沿用现有 `normalizePath`（8.3 短名展开 + Clean + 小写）+ `e == d || HasPrefix(e, d+"\\")` 防前缀误判
- 判定顺序不变：`CIV_NO_BOOTSTRAP` 非空 → 关；`Bootstrap=="off"` → 关；exe 为空 → 开（不阻断）；exe 命中任一易失根 → 关
- 注释英文（本项目代码注释风格；jvm 源为中文，平移时翻译而非照抄）

### 测试

- 单测表驱动矩阵平移 jvm：`isUnderDir`（短/长名、大小写、正反斜杠、尾分隔符、前缀陷阱）、`exeInVolatileDir`（热缓存默认根 / 自定义 GOCACHE / GOTMPDIR / 安装目录 / 空 exe）、`bootstrapEnabled`（三层开关 × 热/冷/自定义/持久化场景）、`volatileDirs`（顺序 / off / 空值 / UserCacheDir 空 / 相对路径）、`goEnvFileDirs`（重复键 / CRLF / 注释与小写键 / 值原样 / 缺失文件 / off）、`currentVolatileDirs`（env 覆盖文件值 / GOENV=off）
- 集成脚本新增守卫节，**`CIV_TEST_REGISTRY=1` 门控**（用户既定规则：触注册表测试仅 CI 隔离 VM，日常本机默认跑跳过；jvm 是无条件跑，此处按本项目规则收紧）：
  - G1（≈jvm 27g）：`CIV_NO_BOOTSTRAP=` 置空后 `go run . version` ×2（冷/热缓存）→ 断言注册表用户 PATH 不含 `go-build`
  - G2（≈jvm 27h）：`GOENV` 指向含 `GOCACHE=<scratch>` 的 go env 文件，`go run` ×2 → 断言 PATH 不含 `guard-goenv`
  - G3（替代 jvm 27i/27j，本项目无 doctor/init 入口）：易失副本跑 `version` 两个分支——GOCACHE env 分支 + 重定向 LOCALAPPDATA 下的默认根分支 → 退出 0 且 PATH 无对应条目
- **污染自清兜底**：`assert_path_absent` 检出污染时，先按原始值（`REG_EXPAND_SZ`、不展开变量）过滤含标记条目写回注册表，再 fail——守卫回归从「真机污染 + 失败」降为「失败 + 机器干净」，本机受控真跑因此安全
- **修复完成的最终判定 = 守卫节真实跑过**（用户 2026-12-03 明确）：单测全绿后本机受控真跑一次 `CIV_TEST_REGISTRY=1 bash scripts/integration-test.sh`；CI online-smoke 补 `CIV_TEST_REGISTRY=1` 做持续验证

### 文档同步

- 新建 `.trellis/spec/backend/bootstrap-guard.md`（英文，适配本项目：单一写入口、无 profile 写入侧），登记 `spec/backend/index.md`
- main.go 启动注释同步易失根覆盖范围；CHANGELOG.md Unreleased 记 fix

## Acceptance Criteria

- [ ] `go run .` 冷缓存（Temp）、热缓存（默认 go-build 根）、`go env -w GOCACHE` 持久化、GOTMPDIR 四类易失位置全部被守卫拦截（单测矩阵覆盖）
- [ ] go env 文件解析契约：优先级 env > 文件 > 默认、`GOCACHE=off` 跳过、重复键末次生效、CRLF/注释/小写键容错、缺失文件不报错
- [ ] `bootstrapEnabled` 判定顺序回归测试：CIV_NO_BOOTSTRAP > ldflags off > exe 空放行 > 易失根命中
- [ ] 集成守卫节四用例在 `CIV_TEST_REGISTRY=1` 下通过；未设时干净跳过（日常本机默认集成跑零注册表接触）
- [ ] **本机受控真跑 `CIV_TEST_REGISTRY=1 bash scripts/integration-test.sh` 全绿**（单测先绿；守卫节真实执行而非 skip）——修复完成的判定依据
- [ ] 自清兜底经故障注入验证：临时破坏守卫（如注释掉默认根）跑一次，断言失败且注册表无残留污染，随后还原
- [ ] `go vet` / `go test` / `go test -race` 全绿；`bash -n scripts/integration-test.sh` 通过
- [ ] spec 契约文档落地并登记 index；CHANGELOG Unreleased 有对应 fix 条目

## Non-goals

- 不修复 cmd 包 Linux 交叉编译既有问题（HEAD 既有，与本任务无关）
- 不导出 `ExeInVolatileDir`（本项目无第二写入口，YAGNI；spec 记录契约：未来新增写入口必须复用该判定并届时导出）
- 不改 Makefile（dev 构建 `Bootstrap=off` 注入已就绪）；不动 upgrade/skill/completion（均不写用户持久路径）

## Notes

- 移植蓝本：jvm 仓库 `e76de34`（`D:\code\jvm`，只读参考，不修改）；契约文档 `D:\code\jvm\.trellis\spec\backend\bootstrap-guard.md`
- 技术设计见 design.md；执行清单见 implement.md；调研见 research/go-run-volatile-exec.md
