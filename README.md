# EcoPaste

macOS 优先的本地剪贴板管理器。

EcoPaste **2.0.0** 使用 **Go + NSGo + AppKit** 全新开发，旧 Tauri 项目仅作功能与实现参考。

## 当前仓库

| 路径 | 内容 |
| --- | --- |
| `cmd/ecopaste/` | NSGo 应用入口与打包配置 |
| `internal/app/` | 应用编排、托盘与快捷键 |
| `internal/native/macos/` | AppKit 原生视图桥接 |
| `internal/storage/` | 数据目录与 storage 锚点 |
| `internal/settings/` | `settings.json` 模型、patch 与持久化 |
| `docs/nsgo-migration/` | 迁移分析、目标架构、阶段计划、功能对照、风险与清理记录 |
| `AGENTS.md` | 项目长期开发规范 |

旧栈源码统一在 [pre-refactor-tauri-v2](https://github.com/ayangweb/EcoPaste/tree/pre-refactor-tauri-v2) 历史分支查阅，当前分支不再保留副本。清理记录见 `docs/nsgo-migration/06-cleanup-report.md`。

## 目标

- 当前阶段只支持 macOS，同时构建 Apple Silicon（arm64）与 Intel（x86_64）。
- UI 使用 AppKit 原生控件与系统能力。
- NSGo 负责应用结构、状态、布局和事件编排。
- 保留剪贴板、历史、搜索、分组、收藏、置顶、备注、图片/文件、备份等核心能力。
- **2.0.0 是兼容性基线。** 首次运行前请自行清理低于 2.0.0 的配置和数据。应用不会迁移旧数据，也不支持导入旧版备份；后续版本仅评估 2.0.0 起的向后兼容性。

## 开发

需要 Go 1.27.4+，NSGo CLI 与 `go.mod` 保持一致（当前为 v0.5.0）：

```bash
CGO_ENABLED=0 go install github.com/nsgo-dev/nsgo/cmd/nsgo@v0.5.0
nsgo check -target macos_arm64,macos_x64 cmd/ecopaste
nsgo dev -id com.ayangweb.eco-paste.dev cmd/ecopaste
nsgo build -id com.ayangweb.eco-paste.dev -output build/dev cmd/ecopaste
```

也可以优先使用 `make`：`make dev`、`make build-dev`、`make check`，`make help` 查看全部。`make build` 只用于正式身份构建。

本地开发构建使用独立 bundle ID `com.ayangweb.eco-paste.dev`，数据写入 `~/Library/Application Support/com.ayangweb.eco-paste/dev`。开发身份优先于 `ECOPASTE_MODE`，即使设置 `ECOPASTE_MODE=prod` 也不会读取正式数据。开发构建如果误用正式 bundle ID 会直接退出，避免与已安装版本共享 LaunchServices、登录项或设置。`ECOPASTE_HOME` 可指向测试用目录。

迁移优先级与验收项见 `docs/nsgo-migration/03-migration-plan.md` 与 `04-feature-parity-checklist.md`。

## 发布

正式包通过 `.github/workflows/release.yml` 发布：打 `v<version>` 标签后，工作流会运行检查、构建 Apple Silicon（arm64）与 Intel（x86_64）DMG、为安装包做 EdDSA 签名并生成 appcast，然后创建 GitHub Release。

- 版本与构建号在 `cmd/ecopaste/nsgo.yaml`：`version` 与 `build_number` 必须一起递增。
- 发布说明由 `CHANGELOG.md` 与 `CHANGELOG.zh-CN.md` 生成，不再维护 `docs/releases/*.md`；发布前把对应版本的 `Unreleased` / `未发布` 改为实际日期。
- 校验双语条目：`python3 scripts/check-changelog-sync.py`。
- GitHub Release 正文：`scripts/release-notes.sh --tag v<version> --mode github --assets-dir cmd/ecopaste/build/releases`，双语 Changelog 后会追加实际构建产物的下载区。
- 本地生成 appcast 更新说明：`scripts/release-notes.sh --tag v<version> --mode appcast`，再运行 `NSGO_UPDATES_KEY=... nsgo build -release-notes build/appcast-notes.md cmd/ecopaste`。
- Sparkle 私钥只存放在 GitHub Actions secret `NSGO_UPDATES_KEY`，不要写入仓库。

## License

[Apache License 2.0](./LICENSE)
