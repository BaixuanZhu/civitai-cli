# 技术设计 — bootstrap 守卫覆盖易失目录

> 移植蓝本：jvm `e76de34`（`D:\code\jvm`，只读）。本文只列 civitai-cli 侧的差异化决策与接线；判定契约的完整表述以本任务产出的 `.trellis/spec/backend/bootstrap-guard.md` 为准。

## 1. 与 jvm 的差异表（移植时逐条对照）

| 项 | jvm | civitai-cli | 决策 |
|---|---|---|---|
| 写用户环境的入口 | 启动自举 + `shell.EnsureIntegration` + `doctor --fix` + `init --install` | **仅 main.go 启动自举一处**（审计确认：completion 只打印、skill 写 home 文件不含 exe 路径、upgrade 只动 exe 自身目录） | 只守启动路径；不新增导出 API |
| 共享判定 `ExeInVolatileDir()` | 导出（3 个外部调用方） | 无第二调用方 | **不导出**，保留包内 `exeInVolatileDir` 纯函数；spec 记录「未来写入口必须复用，届时再导出」 |
| 环境开关 | `JVM_NO_BOOTSTRAP` | `CIV_NO_BOOTSTRAP`（已存在） | 沿用 |
| 代码注释语言 | 中文 | 英文 | 平移时翻译 |
| 集成守卫用例 | 无条件跑（27g-27j） | **`CIV_TEST_REGISTRY=1` 门控**（用户既定规则：触注册表测试仅 CI 隔离 VM） | 收紧；ci.yml online-smoke 补该 env |
| profile 断言 | PS5/PS7/bashrc 三处 | 本项目不写 shell profile | 只保留注册表 PATH 断言 |
| jvm 27i/27j（init --install / doctor --fix） | 有 | 无对应命令 | 替换为「易失副本跑 `version`」两分支（见 §4 G3） |

## 2. 守卫核心设计（internal/app/bootstrap.go）

签名变化（对照 jvm，收显式参数保持纯函数可表测）：

```go
var Bootstrap = "on"                    // 不动
func BootstrapEnabled() bool            // 改为 bootstrapEnabled(currentExe(), os.Getenv("CIV_NO_BOOTSTRAP"), currentVolatileDirs())
func bootstrapEnabled(exe, noBootEnv string, dirs []string) bool  // 原 (exe, noBootEnv, tempDir string)
func currentExe() string                // 新增：os.Executable 失败返回 ""
func currentVolatileDirs() []string     // 新增：唯一读环境处
func volatileDirs(tempDir, goTmpDir, goCache, userCacheDir string) []string
func goEnvFile() string                 // GOENV 非空且非 off 用其值，否则 {UserConfigDir}\go\env
func goEnvFileDirs(file string) (goCache, goTmpDir string)
func exeInVolatileDir(exe string, dirs []string) bool             // 包内，不导出
func isUnderDir(exe, dir string) bool   // 原 isUnderTemp 改名泛化，逻辑不变
// normalizePath / longPathName 不动（与 jvm 逐字一致）
```

契约要点（与 jvm spec §3 一致）：

- **易失根集合顺序固定**：Temp → GOTMPDIR → GOCACHE → `{UserCacheDir}\go-build`；允许重复；收集规则 TrimSpace / 空跳过 / `GOCACHE=off`（EqualFold）跳过 / 相对路径 `filepath.Abs`（失败跳过）/ UserCacheDir 失败不加入默认根
- **取值优先级**：环境变量（非空）> go env 文件 > 默认值——`go run` 子进程 `GOCACHE` env 为空，必须自行拼默认根；`go env -w` 写在 `%AppData%\go\env`（UserConfigDir，注意与 UserCacheDir 的 `%LocalAppData%` 区分），不进环境变量
- **go env 文件解析**：`KEY=VALUE`、key 以 A-Z 开头（忽略注释/空行/非法行/小写键）、重复键末次生效、值原样（不展开变量/不去引号）、行尾 `\r` 裁掉、文件缺失/不可读返回空
- **判定顺序**：`CIV_NO_BOOTSTRAP` TrimSpace 非空 → 关；`Bootstrap=="off"` → 关；exe 空 → 开；`exeInVolatileDir` 命中 → 关
- **开关与位置分离**：位置判定不看 env/ldflags 开关（jvm 的教训：显式修复操作不受自动开关影响；本项目虽无显式修复入口，结构上保持分离，未来加入口时无需返工）

## 3. main.go 接线

仅注释更新（第 27-29 行启动维护注释补「易失目录（Temp/GOTMPDIR/GOCACHE/构建缓存/go env 持久化配置）」），路由逻辑零改动。

## 4. 集成测试设计（scripts/integration-test.sh）

**门控**：整节包在 `if [ -n "${CIV_TEST_REGISTRY:-}" ] && command -v go` 里，否则 echo skip。理由：断言本身只读注册表，但守卫若回归，`go run` 会真写 HKCU PATH——按用户既定规则（m4 PRD：注册表测试仅 CI 隔离 VM）日常本机默认跑跳过。jvm 无条件跑是因其 runner 一次性；本项目开发者本机跑集成是既定用法。**例外**：本任务验收包含一次本机受控真跑（用户 2026-12-03 明确要求修复以集成真实验证为准），在单测全绿 + 自清兜底就绪后执行。

**辅助函数**（移植 jvm，删 profile 侧，加自清兜底）：

```bash
user_path_raw()       # powershell 读 HKCU:\Environment Path（DoNotExpandEnvironmentNames）
assert_path_absent()  # 描述 + 子串；命中 → remove_path_entries_containing 自清 → ✗ exit 1
remove_path_entries_containing()  # 自清兜底：读原始 PATH → bash 过滤含 needle 条目
                      # （大小写不敏感）→ reg add /t REG_EXPAND_SZ 写回（保类型、
                      # 不展开变量；jvm 用 .NET Set 会展开成 REG_SZ，此处改进）
```

**用例**（放在本地文件操作节之后、upgrade 节之前——upgrade 会替换 $EXE，G3 要复制它）：

- **G1 go run 冷/热缓存**：`CIV_NO_BOOTSTRAP= go run . version` ×2 → `assert_path_absent ... "go-build"`
  - 隔离红利：脚本已把 LOCALAPPDATA 重定向进 scratch，go 工具链默认缓存根跟随进 scratch——冷热缓存都落在 `$ISO/localappdata/go-build`，被测 civ 子进程算出的默认根也是它，机制验证完整且**不碰真实 go 缓存**；零三方依赖（零-dep 契约）保证无模块下载
- **G2 GOENV 持久化 GOCACHE**：scratch 下造 `goenv` 文件写 `GOCACHE=<scratch>/guard-goenv/cache`（cygpath -w），`GOENV=... CIV_NO_BOOTSTRAP= go run . version` ×2 → 断言 PATH 无 `guard-goenv`；跑完 `rm -rf`
- **G3 易失副本**（替代 jvm 27i/27j）：复制**节内现建的 Bootstrap=on exe**（`go build` 源码默认值；`$EXE` 是 ldflags Bootstrap=off 的 dev 构建，会在开关层拦截、永远走不到位置判定分支，G3 将形同虚设）到两处各跑 `version`，断言退出 0 + PATH 无对应条目：
  - G3a GOCACHE env 分支：`$WORK/guard-cache/aa/<64hex>-d/civ.exe`，以 `GOCACHE=<guard-cache>` 运行
  - G3b 默认根分支：`$ISO/localappdata/go-build/aa/<64hex>-d/civ.exe`，无 GOCACHE（吃重定向 LOCALAPPDATA 的默认根）
  - 副本同时经过 `upgrade.CleanupStaleBak()`（无 .bak，无害）；守卫若失效，写入的是 scratch 路径，断言即捕获

**回归污染兜底**：自清失败或断言失败均 exit 1 并大字提示手工核对 HKCU\Environment\PATH；脚本头注释「never touch PATH/registry」补充说明守卫节在门控下的例外语义。**自清有效性用故障注入验证一次**：临时注释掉 `volatileDirs` 的默认根追加 → 受控真跑 → G1 断言失败且 PATH 无残留 → 还原代码。

## 5. CI 接线

`.github/workflows/ci.yml` online-smoke job env 补 `CIV_TEST_REGISTRY=1`（unit-test job 已有；该 job 本就是 schedule/dispatch 才跑的隔离 runner）。其余 workflow 不动。

## 6. 单测矩阵（internal/app/bootstrap_test.go）

平移 jvm 六组测试（翻译注释）：`TestIsUnderDir`（改名自 TestIsUnderTemp 并扩例：前缀陷阱 `go-build2`、正反斜杠、尾分隔符）、`TestExeInVolatileDir`、`TestBootstrapEnabled`（三层开关 × 位置场景全组合）、`TestVolatileDirs`、`TestGoEnvFileDirs`（用 t.TempDir 造 goenv 文件）、`TestCurrentVolatileDirs`（t.Setenv 覆盖 GOCACHE/GOTMPDIR/GOENV）。全部纯函数/临时文件，零注册表接触，本机可跑。

## 7. 文档落地

- `.trellis/spec/backend/bootstrap-guard.md`：**英文**（本项目 spec 全部为英文），结构参照 jvm 同名文档（Scope/Signatures/Contracts/Error Matrix/Good-Bad Cases/Tests/Wrong-vs-Correct/常见坑），内容按本项目裁剪（单一写入口、无 profile 侧、CIV_TEST_REGISTRY 门控）；登记 `spec/backend/index.md`
- `CHANGELOG.md` Unreleased 节加 fix 条目（Keep-a-Changelog，标题格式是 release awk 机器契约，不动既有节）

## 8. 兼容与回滚

- 行为变化只是「该拦的拦住」：正常安装（Program Files / 用户目录 / `go build -o` 任意非易失目录）首次自举不受影响；`go install` 产物在 `GOPATH\bin`（非易失）不受影响
- 无状态/无迁移；回滚 = revert 单个 commit
- 已知边界（与 jvm 一致，写入 spec）：exe 路径不存在时 `normalizePath` 回退 Clean+小写可能漏判；`GOROOT/go.env` 不在解析范围
