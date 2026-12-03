# 执行清单 — bootstrap 守卫覆盖易失目录

> 移植源 `D:\code\jvm` @ `e76de34` 只读。顺序：守卫核心 → 单测 → 集成 → CI → 文档。每步跑对应验证再进下一步。

- [ ] 1. `internal/app/bootstrap.go`：`bootstrapEnabled` 改收 `dirs []string`；新增 `currentExe` / `currentVolatileDirs` / `volatileDirs` / `goEnvFile` / `goEnvFileDirs` / `exeInVolatileDir`（包内不导出）；`isUnderTemp` → `isUnderDir`；`normalizePath`/`longPathName` 不动；注释英文
  - 验证：`go build ./internal/app/`
- [ ] 2. `internal/app/bootstrap_test.go`：六组表驱动测试（design §6），保留并扩展既有 Temp 用例
  - 验证：`go test ./internal/app/ -v` 全绿；`go test -race ./internal/app/`
- [ ] 3. `main.go` 启动维护注释补易失根覆盖范围（仅注释）
  - 验证：`go vet ./...`
- [ ] 4. `scripts/integration-test.sh`：`user_path_raw` / `assert_path_absent` / `remove_path_entries_containing`（自清兜底，reg add 保 REG_EXPAND_SZ）+ 守卫节 G1/G2/G3a/G3b（`CIV_TEST_REGISTRY=1` + `command -v go` 门控，位置在 upgrade 节前）；脚本头隔离注释补例外说明
  - 验证：`bash -n scripts/integration-test.sh`；本机默认跑 `bash scripts/integration-test.sh`（守卫节显示 skip，其余不回归）
- [ ] 5. `.github/workflows/ci.yml`：online-smoke job env 补 `CIV_TEST_REGISTRY=1`
  - 验证：`python -c "import yaml; yaml.safe_load(open('.github/workflows/ci.yml'))"`
- [ ] 6. `.trellis/spec/backend/bootstrap-guard.md`（英文）+ 登记 `spec/backend/index.md`
  - 验证：对照 design §2 契约逐条核对签名与错误矩阵
- [ ] 7. `CHANGELOG.md` Unreleased 节 fix 条目
  - 验证：awk 截取 Unreleased 节成功（release 机器契约）
- [ ] 8. **本机受控真跑（修复完成的判定依据，用户 2026-12-03 明确）**：步骤 1-3 单测全绿后，故障注入验证自清（临时破坏默认根 → 跑 → 断言失败且 PATH 无残留 → 还原），再 `CIV_TEST_REGISTRY=1 bash scripts/integration-test.sh` 全量真跑（守卫节真实执行）
  - 验证：守卫节四用例 ✓；全脚本 exit 0；真跑前后 `user_path_raw` 快照比对零变化
- [ ] 9. 全量质量门 + trellis-check
  - 验证命令见下；CI online-smoke 的持续验证留 push 后（外部可见动作先征求同意）

## 验证命令

```bash
gofmt -l internal/ main.go          # 无输出
go vet ./...
go test ./...                       # 本机全绿（注册表用例默认 skip）
go test -race ./internal/app/ ./internal/env/
bash -n scripts/integration-test.sh
bash scripts/integration-test.sh    # 本机默认：守卫节 skip，其余全绿
```

本机可选冒烟（只读注册表断言，符合「只读查询本机允许」；若意外污染按 spec 错误矩阵排查并手工删条目）：

```bash
CIV_NO_BOOTSTRAP= go run . version && CIV_NO_BOOTSTRAP= go run . version
powershell -NoProfile -Command "(Get-Item 'HKCU:\Environment').GetValue('Path','','DoNotExpandEnvironmentNames')" | grep -i go-build && echo POLLUTED || echo CLEAN
```

## 回滚点

- 步骤 1-3 为纯代码改动，revert 即回滚；步骤 4-5 测试/CI 改动独立可 revert；无状态、无迁移
