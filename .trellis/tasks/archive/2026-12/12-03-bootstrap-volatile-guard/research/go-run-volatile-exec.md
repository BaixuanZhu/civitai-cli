# 调研：go run 执行位置与 civ 侧审计事实

## Go 1.27 `go run` 执行位置（jvm 侧实测结论，本项目直接采信）

详细实测记录见 jvm 仓库 `D:\code\jvm\.trellis\tasks\12-03-bootstrap-guard-volatile-dirs\research\go-run-exec-location.md`（含逐命令输出）。要点：

1. **热缓存**：`go run` 直接执行构建缓存中的二进制 `{UserCacheDir}\go-build\<2hex>\<64hex>-d\<name>.exe`（Windows 即 `%LocalAppData%\go-build\...`），**不在系统 Temp 下** → 只查 Temp 的守卫漏判。
2. **冷缓存**：`{Temp}\go-build<N>\b001\exe\` —— 现有守卫唯一能拦的场景。
3. **`go run` 子进程里 `GOCACHE` 环境变量为空**：即使 exe 就落在 `{UserCacheDir}\go-build` 下。只读 env 拼不出真实缓存根，必须自行拼默认根。
4. **`go env -w GOCACHE=...` 持久化在 `%AppData%\go\env`**（`os.UserConfigDir()`，非 LocalAppData），不进环境变量；`GOTMPDIR` 同理。取值优先级与 Go `cfg.Getenv` 一致：环境变量（非空）> go env 文件 > 默认值。
5. `go.mod` 声明 `go 1.27`，上述行为即本项目工具链行为。

## civ 侧审计事实（2026-12-03 本会话核对）

- **写用户持久状态入口唯一**：`main.go:35-36` → `env.EnsureUserPath()`（HKCU\Environment\PATH，syscall 手写，幂等追加）。逆向 `unbootstrap` 只做移除。无 doctor / init --install 类旁路（jvm 的三个旁路在本项目不存在）。
- completion 仅打印脚本；skill 写 home 下文件但不含 exe 路径；upgrade 自替换与 `CleanupStaleBak` 只动 exe 自身目录——均不构成易失路径固化向量。
- 现有缓解均护不住裸 `go run .`：Makefile 仅对 `make build` 注入 `Bootstrap=off`（`Makefile:33`）；integration-test.sh 全局 `export CIV_NO_BOOTSTRAP=1`（`scripts/integration-test.sh:57`）；ldflags 源码默认值 `"on"`。
- 路径比较基建已就绪：`normalizePath`（8.3 短名 `GetLongPathName` + Clean + 小写）与 jvm 修复版逐字一致，直接复用。
- 既有单测 `bootstrap_test.go` 仅 Temp 用例；`internal/env/path_windows_test.go` 的注册表用例已按 `CIV_TEST_REGISTRY=1` 门控（用户既定规则：触注册表测试仅 CI 隔离 VM，本机禁止）——集成守卫节沿用同一门控。
- 集成脚本已把 `USERPROFILE/APPDATA/LOCALAPPDATA` 重定向进 scratch（`scripts/integration-test.sh:68-71`）：守卫用例里 `go run` 的默认缓存根跟随进 scratch，机制验证完整且不碰真实 go 缓存；零三方依赖保证无模块下载。
- 既有问题不在范围：cmd 包 Linux 交叉编译失败（HEAD 既有，bootstrap.go 无 build tag 的 Windows syscall 所致，本任务不新增 syscall 调用，不恶化）。

## 移植源

- 修复 commit：`D:\code\jvm` @ `e76de34`（fix(app): 自举守卫覆盖 Go 构建缓存等易失目录）
- 契约文档：`D:\code\jvm\.trellis\spec\backend\bootstrap-guard.md`
- 集成用例参照：`D:\code\jvm\scripts\integration-test.sh` 27g-27j 节 + `user_path_raw`/`assert_path_absent` 辅助函数
