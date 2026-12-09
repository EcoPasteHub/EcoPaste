# 15 · 跨平台架构准备

## 目标与检查基线

2026-12-09 从 `27bcc947` 检查当前全部 Go 包、入口、构建配置和两轮自定义代码审计。当前仍只构建、运行和验收 macOS；准备跨平台意味着减少可避免的平台耦合，不代表 Windows/Linux 已可构建或功能通过。

本轮用户明确授权按功能模块修改、验证、提交并推送到 `refactor/nsgo-migration`。此授权只覆盖本文的架构准备，不改变仓库默认保留工作区供审阅的 Git 规则。

判断依据：

- 业务模块继续通过消费方定义的窄接口使用平台能力，不增加全应用 `Platform` 总接口或空后端。
- 官方服务可通过生命周期与异步状态合理接入时，优先调整调用流程，而非因签名不同继续重复实现。
- 只有已被 app、UI、原生层共同消费的纯数据和规则提前公共化；原生绘制、线程和交互语义留在 AppKit 层。
- 不升级依赖、不改变数据格式、不增加 Windows/Linux 实现，也不引入跨平台 UI 框架。

## 当前能力与边界

| 模块/能力 | 当前实现与性质 | 本轮决定 |
| --- | --- | --- |
| 剪贴板业务 | `internal/clipboard`：格式选择、去重、敏感检测、回环保护、清理，无 AppKit 导入 | 保留通用核心；现有 `Source` / `Writer` 已是合适扩展点 |
| 剪贴板系统访问 | `native/macos/pasteboard.go`：同步多表示读取、文件对象、写回与 changeCount | 保留。NSGo 的异步快照/写入不能直接接入当前“写回后注入粘贴”时序；未来平台实现现有接口 |
| 来源应用 | `sourceapp` 权限词汇和策略通用；`NSWorkspace` 抓取瞬间前台应用、运行中应用观察属于 macOS | 保留。Passwords/Keychain 默认规则继续作为 macOS 策略，不制作通用应用发现接口 |
| 全局快捷键 | EcoPaste 自建 Carbon 注册、回调与解绑；NSGo v0.5.0 已有注册状态和 owner 生命周期 | 采用 NSGo。按 owner 释放/重建实现录制暂停，观察每个注册状态保留错误反馈与失败回滚 |
| 快捷键录制与显示 | NSEvent 键码、本地监听、Command glyph 和统一输入框 | 保留原生控件。仅在注册边界把存储键名转换为 NSGo 支持的键名 |
| 登录启动 | EcoPaste 自建 `SMAppService`；NSGo 已有平台服务 | 采用 `desktop.SetLaunchAtLogin` / `LaunchAtLogin`，读后校验，失败不持久化开关 |
| 采集格式优先级 | `settings` 定义五类表示与规范化，原生设置页重复维护相同规则 | 抽成无依赖领域叶子包，settings、clipboard、app、native 共用 |
| 历史/预览/拖拽数据 | app/UI 的纯数据接口借用了 darwin-only `macos.HistoryFile` / `DragPayload` 等类型 | 移到纯 Go 展示契约包；原生视图直接消费，不留 macos 类型别名 |
| 设置展示数据与事件 | `SettingsValues` 等纯数据位于 macOS 渲染包，app/UI 直接使用 | 转移到同一展示契约包；控件、事件调度和设置持久化各留原层 |
| 数据库 | `database/sql` + `modernc.org/sqlite`；schema、FTS5、单连接受控写入、元数据规则通用 | 保留，无需重新封装数据库接口 |
| 设置与存储 | 当前格式、patch/merge、哈希资源路径、图片缩放和清理通用 | 保留；构建身份、系统根目录和文件原子替换另有平台边界，见下文 |
| 备份 | 标准库 ZIP、x/crypto 加密与应用容器契约，无原生 UI 依赖 | 保留通用格式和流程，文件选择器/密码输入留原生层 |
| 日志与缓存 | slog/lumberjack、异步队列、保留策略、有界缓存 | 已复用成熟库；其余为产品策略和资源所有权，不为减少行数替换 |
| 国际化 | go-i18n 消息目录 + NSGo locale/catalog | 已复用成熟方案，保留 |
| 菜单/托盘/主题/更新 | 已接入 NSGo desktop/core 服务，macOS 更新由 Sparkle 负责 | 保留当前接入；平台自己的菜单角色、图标与更新 UI 不提前泛化 |
| 面板/预览/设置 UI | NSGo 窗口壳 + NSPanel、NSTableView、NSPopover、原生控件、统一 Transition | 保留 macOS 原生渲染；未来 renderer 复用业务和数据契约，不共享 AppKit 视图 |
| 权限、粘贴注入、音效 | AX/FDA/TCC、CGEvent Command-V、NSSound | 保留 macOS 特性；即时权限复核与输入注入之间不插入异步查询 |
| 单实例/窗口状态 | flock + SIGUSR1，AppKit screen points | 保留当前实现，未来平台有实际需要时再定义消费方接口与坐标约定 |

## NSGo 官方能力复核

固定依赖仍是 **NSGo v0.5.0**。依据该 tag 的 `desktop/app.go`、`core/window.go`、`core/reactive.go`、`internal/platform/macos/hotkey.go`、`internal/platform/macos/login.go`、`nsgotest/nsgotest.go` 和对应测试：

- `desktop.RegisterHotKey` 返回 `HotKey`，`State()` 可观察 `Pending`、`Registered`、`Taken`、`Unsupported`。状态足以区分逐键占用和不支持；不需要复制 Carbon 错误码和处理器。
- 注册跟随当前 owner；`Scope.Child` + `child.Run` 使绑定归属明确，`Dispose` 自动解绑。录制时释放 owner、结束时创建新 owner，即可复用官方生命周期。动作本来就在 NSGo 图 goroutine，不需要自定义 Carbon → `Post` 回调桥接。
- 设置编辑目前已在 worker 中执行，可以把操作投递到图线程并等待注册状态；启动等图线程调用必须直接异步启动，不能阻塞图线程。需要取消、超时和过期回复防护。
- NSGo 的键名归一化不覆盖 `ArrowUp/Down/Left/Right`、`Esc`；当前存储名继续有效，在注册边界映射为 `up/down/left/right/escape`。这是当前两种 API 的适配，不是旧数据兼容层。
- `SetLaunchAtLogin` 和随后的 `LaunchAtLogin` 在平台队列中顺序处理；查询可检测请求与可观测启用状态不一致。开启且已启用可跳过重复注册；关闭不能因初次查询 false 就跳过，因为“等待批准”同样返回 false，仍需发出注销命令。bool API 无法证明待批准项的注销结果或返回全部失败原因。
- macOS `SMAppService` 的“需要用户批准”原实现视为成功，NSGo 查询只把已启用视为 true。本轮采用“实际未启用则提示去系统登录项处理，保留原开关”的语义，不能声称直接 bool API 仍能区分所有系统失败原因。
- `runProgress.Finish` 由 `app.Post` 调回图线程；备份导入后的同步等待必须放在 `Work` worker 或另起有界任务，不能直接在 Finish 等待热键/自启查询。

此前 [12](./12-custom-code-replacement-audit.md) / [14](./14-custom-code-replacement-audit-round2.md) 以同步 API 与全部细节不变为替换前提，故保留热键和自启。本轮通过调整编排满足实际行为，相关保留结论以本文的实施记录为准；其他能力仍按具体语义评估。

官方源码入口：<https://github.com/nsgo-dev/nsgo/tree/v0.5.0>。本轮不修改 NSGo 内部代码，也不访问其未公开 API。

## 实施顺序

| 顺序 | 独立模块 | 验证重点 | 状态 |
| --- | --- | --- | --- |
| 1 | NSGo 全局快捷键 | 动作图线程归属、逐键失败、修改回滚、清空、暂停/恢复、退出取消、别名映射 | 已实施，物理全局触发仍待复验 |
| 2 | NSGo 登录启动 | 查询/设置/复核顺序、无变化跳过、未生效/取消、设置持久化与启动/备份入口 | 已实施，签名安装包重新登录待验收 |
| 3 | 历史与拖拽展示契约 | 所有 props/事件类型同步改名、历史/文件/预览/拖拽回归、纯数据依赖图 | 已实施，原生像素基线一致 |
| 4 | 设置展示契约 | 设置值、来源应用选择、快捷键接受/拒绝事件、原生控件 reconciliation | 已实施，隔离设置交互通过 |
| 5 | 采集格式与优先级 | 空/部分/重复/未知值/幂等、业务采集选择、原生设置排序、叶子依赖 | 已实施，自动验证通过 |
| 6 | 图像文件元数据 | 标准解码器注册、缺失/损坏/目录回退、列表与预览尺寸复用 | 已实施，存储与 app 回归通过 |
| 7 | 快捷键录制规则 | 录音状态机、修饰键顺序、独立功能键、存储键名与 app 校验共用 | 已实施，纯逻辑与原生录制测试通过 |
| 8 | 面板与分组展示契约 | 复用 `PanelDisplay`/`PanelBehavior`/`GroupOption`，删除 UI 重复结构 | 已实施，UI/app 设置与面板测试通过 |
| 9 | 历史列表视图模型 | 历史查询/条目/预览/打开行为及行格式化移出 UI 包，app 业务模型不再依赖 UI 数据类型 | 已实施，presentation/app/UI 测试通过 |
| 10 | 应用元数据契约 | `RunningApp` 从 macOS 桥接移到 `sourceapp.AppInfo`，注册表业务逻辑只依赖公共应用元数据 | 已实施，sourceapp/native/app 测试通过 |
| 11 | 字节大小展示 | `formatBytes` 移到 `presentation.FormatBytes`，文件行、预览、备份与托盘共用 | 已实施，presentation/app 测试通过 |

每项完成后先运行 `gofmt`、`go vet ./...`、`go test ./...`；涉及并发追加 `CGO_ENABLED=1 go test -race ./...`；涉及 NSGo/原生 UI 追加 `nsgo check/test/build cmd/ecopaste`，使用与依赖一致的 v0.5.0 CLI。构建使用开发 bundle ID 和独立数据目录。根据涉及路径操作 macOS 实际流程，明确区分自动化测试、原生程序验证与人工/物理验收。

## 复审后保留的平台专属实现

2026-12-10 在完成第 6–11 项公共能力抽离后再次按包复核。以下实现仍直接依赖 AppKit、TCC/CGEvent 或 macOS 打包事实，保留原生实现比增加平台抽象更可靠；未来平台应在自己的适配层重新实现，而不是让业务模块直接依赖这些细节：

- 剪贴板同步读写：`NSPasteboard` 多表示读取、文件 URL、写回后立即发送 Cmd+V 的时序，NSGo 异步剪贴板 API 无法完整替代。
- 权限与粘贴：AX 同步探针、完全磁盘访问判定、`tccutil` 重置和 CGEvent 按键注入属于 macOS 系统能力，继续留在对应平台层。
- 面板与窗口：非激活 `NSPanel`、失焦策略、三种打开位置、固定窗口、`NSScreen` 坐标和窗口状态保存都是 AppKit 交互语义。
- 通知渲染：`NoticeAction` 的回调在主线程执行，`NoticeHandle` 持有窗口 host/epoch 生命周期；只共享数据会把平台所有权伪装成纯数据，因此继续留在 `internal/native/macos`。
- 原生对话框与文件面板：`NSAlert` accessory、`NSSecureTextField`、`NSOpenPanel`/`NSSavePanel` 的同步调用和面板层级属于 macOS 原生体验。
- 应用发现与图标：`NSWorkspace`/`NSRunningApplication` 的枚举、bundle 解析和图标栅格化是平台能力；公共的 `sourceapp.AppInfo` 只是数据契约。
- 单实例与打包身份：当前 `flock` + `SIGUSR1` 仅 macOS 使用，`.app/Contents/MacOS` 与 bundle ID 决定 dev/prod 数据根；未来平台需要各自的单实例与打包事实，不提前抽象。
- 托盘、菜单、主题和更新：已使用 NSGo 的跨平台 desktop/core 服务；Sparkle/appcast 和平台菜单角色继续由平台集成负责。
- 设置值编码（保留时长字符串、排序/删除枚举）与文件条目摘要目前只有 app 一个消费者，且依赖本地化文案；先留在 app 编排层，等 Windows/Linux 设置页或列表真正复用同一套 view model 时再按消费方接口提取，避免为单一消费者预建包。

这些条目不需要为了“架构统一”再包一层接口；只有在新增平台出现实际消费者时，才按消费方需求定义窄接口。

## 后续平台接入时才处理的事项

- `renameio/v2 v2.0.2` 的 README 明确不在 Windows 导出功能。当前设置、备份和存储虽然没有 AppKit 依赖，仍不能据此宣称可直接在 Windows 构建；届时评估成熟原子替换实现，保留当前 macOS 的写入可靠性。
- `storage.Mode` 当前根据 `.app/Contents/MacOS`、bundle ID 和开发构建标记隔离 dev/prod。未来平台的打包事实由启动装配层提供，不能提前删除开发数据保护或改动数据根契约。
- 历史中的外部文件路径、来源应用 ID 和窗口坐标分别属于来源主机、平台应用标识、AppKit 坐标；备份格式可复用不等于外部资源与窗口状态可跨系统直接使用。当前不新增路径格式探测、旧数据转换或迁移。
- 原生通告的 `NoticeAction` 明确在 AppKit 主线程执行，`NoticeHandle` 又持有 host/epoch 生命周期；本轮不把它们假装成纯数据合同。未来如果其他 UI 真正需要，再划分通知状态与 renderer 所有权。
- 不追加 Windows/Linux 构建目标、平台依赖或空 stub；实际引入平台时再按核心、系统服务、原生 UI、发布链路逐层验收。

## 实施与验证记录

### 1 · 全局快捷键

- `app/hotkeys.go` / `hotkeys_registration.go` 改用 NSGo；删除原生 Carbon 注册器、处理器、状态缓存与专用错误文案。录制控件和 macOS 按键显示保持原生。
- 每轮注册有独立 child owner；图线程启动异步，设置/备份 worker 有界等待。每个 binding 的状态都已离开 Pending 后才返回，修改某项时只返回该项的注册错误。录制中的提交临时验证后释放，拒绝保持录制暂停，接受/取消恢复绑定。
- 动作通过 `app.Run` 使用应用 owner，避免录制释放快捷键时同时销毁设置窗口关闭回调。退出、取消和过期回复有回归；快捷键设置事务互斥，回滚不覆盖已被其他操作替换的新值。
- 备份重绑移到 `Work`，`Finish` 只显示结果，避免等待平台回复时阻塞图线程。
- 全仓 `CGO_ENABLED=0 go vet ./...`、`CGO_ENABLED=0 go test ./...`、`CGO_ENABLED=1 go test -race ./...` 通过；v0.5.0 `nsgo check/test cmd/ecopaste` 通过（`test` 为 0 个场景）；开发 ID 的 `nsgo build -installers=false` 通过。
- 隔离开发 bundle、临时数据目录下实际操作设置：录制 `Alt+J` 并持久化、重复录制 `Alt+X` 显示冲突、失焦取消后恢复旧值、重开窗口保留新值；应用菜单快捷键退出后进程以 0 结束，无测试进程残留。工具投递全局快捷键后的窗口观察不足以确认跨应用唤起/隐藏，因此该项和物理键盘、多屏/Spaces、外部应用占用冲突仍待人工复验，不沿用旧 Carbon 实现的真机结论。

### 2 · 登录启动

- 删除 `native/macos/autostart.go` 的 SMAppService 实现和专用错误文案，改用 NSGo 的公开登录启动服务。设置、重置、启动和两种备份入口共享 app 所有的协调器；不增加平台接口或新依赖。
- 设置 worker 持有串行 gate，完成系统查询/设置/复核后才写入配置。开启已生效时不重复注册；关闭始终注销。未观察到请求状态时返回本地化提示，保留原设置。重置的自启校准失败时不重置文件；其他重置副作用仍沿用原流程，不承诺整体事务回滚。
- 每次请求使用 child owner、根 context、5 秒超时和重复/过期回调保护。等待只在 worker；启动异步执行，备份同步放在 `Work`。启动和备份取得 gate 后才读取当前配置，避免排队期间覆盖用户的新选择。
- NSGo 查询只有 bool；false 不能区分未启用、等待批准和查询不可用，也不能证明待批准项已成功注销。平台已接收的 Set 不能被超时撤回；取消后只保证不再发起过期操作或持久化成功，不把此适配描述成完整 SMAppService 状态机。
- `TestAutostart*`、`TestSettingsModel*Autostart*`、`TestSettingsResetKeepsSettingsWhenAutostartFails` 和 `TestBackupMergeSyncsLatestAutostartFromWorker` 覆盖顺序、失败不保存、持久化串行、最新配置读取、晚到/重复回答、超时与退出、启动图线程返回和备份 worker 集成。
- 全仓 `CGO_ENABLED=0 go vet ./...`、`CGO_ENABLED=0 go test ./...`、`CGO_ENABLED=1 go test -race ./...`、格式与 diff 检查通过；v0.5.0 `nsgo check/test/build cmd/ecopaste` 通过（`test` 为 0 个场景，build 使用开发 ID、关闭 installers）。隔离开发 bundle 和临时数据根启动后，设置窗口正常显示关闭的登录开关，退出成功；未改动宿主登录项开关。临时未安装 bundle 的启动注销被系统拒绝并由 NSGo 记录，随后查询仍为 false，符合 bool API 的上述限制。启用/禁用、系统批准、重新登录必须使用签名安装包继续验收，不能沿用旧桥接的开关结论。

### 3 · 历史与拖拽展示契约

- 将 `HistoryFile`、`HistoryRow`、`DragPayload`、`PreviewContent`、`NoteSave`、`PanelBehavior`、`GroupOption`、`PanelDisplay` 从 `native/macos` 移到纯 Go `internal/presentation`。app、UI、AppKit 控件直接依赖公共数据包；没有保留 macOS 别名或兼容包装。独立的 `ui.GroupOption` 仍作为 app service 结果类型。
- 对照基线确认八个结构体字段、字段类型、顺序和 tag 完全一致；控制流、属性/事件名称、渲染保持不变。新包不导入其他包。macOS UI/control 实现仍在 darwin-only 包，数据公共化不代表视图可跨平台构建。
- app/UI/native 全套测试和全仓 Go vet/test/race、格式检查、NSGo 检查与开发构建通过。`TestHistoryFileRowSnapshots` 在隔离基线与当前源码中生成的深浅色、搜索和文件回退快照共 4 张全部字节一致（840×880），覆盖 AppKit 行绘制与键盘选中。深色夹具已有白卡片与部分文字对比异常，基线同样存在；像素一致只证明本次未改变渲染，不代替完整主题验收。预览、拖拽资源生命周期和命名 pasteboard 回归也通过；app 测试覆盖文本富文本、文件 URL 和图像负载。未操作用户剪贴板或历史数据。

### 4 · 设置展示契约

- `SettingsValues`、`SettingsApp`、`SettingsAppSelection`、`SettingsGroup`、`SettingsChange` 归属 `internal/presentation`。设置服务和 UI 直接使用公共类型，AppKit 负责控件、调度和原生窗口；新包仍无 imports。
- 五个结构体字段与基线一致，23 个现有文件的归一化 AST 除类型归属/imports 外一致；没有改变数据格式、事件名或控件行为。`shortcutAccepted`、`sourceApps.mode` 和捕获优先级事件的发送端/断言端同步使用公共类型，没有 macOS 别名。
- 全仓 Go vet/test/race、gofmt/diff 检查、NSGo check/test/build 通过。原生测试覆盖控件路径/加载值、来源应用选择与增删重排、重复值 reconciliation、快捷键录制与确认。隔离开发包实际完成 `Alt+J` 接受、重复 `Alt+X` 拒绝及失焦恢复、文本大小 4→5、优先级文件下移、来源应用模式变更和页面切换后状态保留；独立 settings 文件确认成功值已持久化、被拒快捷键未写入。退出成功，无测试进程残留。

### 5 · 采集格式与优先级

- 将采集表示类型、默认顺序、有效类型判断与去重/补全规则从 `settings` 移到无平台依赖的 `internal/capture`；设置配置、剪贴板采集、app 设置模型与 macOS 设置控件共用同一词汇和规范化逻辑。没有新增平台实现或依赖。
- `settings.json` 仍以相同字符串值保存顺序；Store 对传入的当前格式仍逐项校验，规范化仍在采集和 UI 使用边界执行，保留原有部分值、重复值及未知值处理语义。原生控件继续使用字符串事件值，仅把共享领域类型用于排序规则与标签判定。
- 迁入的测试覆盖空/默认/自定义/部分/重复/未知输入、幂等性、不修改输入、独立默认存储；AppKit 测试覆盖原生列表排序、选中项保持和事件回传。`gofmt`（仓库中实际存在的 Go 文件）、`git diff --check`、全仓 `CGO_ENABLED=0 go vet ./...`、`CGO_ENABLED=0 go test ./...`、`CGO_ENABLED=1 go test -race ./...`、NSGo v0.5.0 `check/test` 与开发身份 build 均通过。`nsgo test` 没有场景；本次未单独做物理键盘/鼠标验收。
- 配置字段类型从本地字符串别名改为 `capture.Kind`，其底层仍是字符串，JSON 值和结构不变；应用仍只支持并验证 macOS，不据此宣称 Windows/Linux 构建或验收通过。

### 6 · 图像文件元数据

- 将 `macos.ImagePixelSize` 移到 `internal/storage`：它只使用 `image.DecodeConfig` 与标准/`x/image` 解码器，没有任何 AppKit 依赖，属于文件图片的公共元数据能力。历史行与 Space 预览直接复用 `storage.ImagePixelSize`，`internal/native/macos` 不再承载该纯 Go 逻辑。
- 解码器注册（GIF/JPEG/PNG/BMP/TIFF/WebP）随能力一起移动；空路径、缺失文件、目录、损坏文件和无法识别的格式仍返回 `false`，调用方保持原来的普通文件回退行为。
- 新增 `TestImagePixelSizeReadsRegisteredFormats` 与 `TestImagePixelSizeRejectsUnreadableInput`；`go test ./internal/storage ./internal/app ./internal/native/macos` 通过。当前仍只验证 macOS 构建，Windows/Linux 的文件图片能力待平台实现时按同一入口接入。

### 7 · 快捷键录制规则

- 新增无平台依赖的 `internal/shortcut`：集中定义修饰键词汇、支持的键名、独立功能键判定、快捷键文本比较和 `Recording` 录制状态机。`internal/app` 的设置校验与 `internal/native/macos` 的录制控件共用这套规则，不再各自维护 `standaloneFunctionKey`/`standaloneShortcutKey`、修饰键表和存储键名映射。
- `Recording` 只处理按顺序的按下/释放/修饰键事件并生成存储字符串；macOS 的键码映射、`⌘`/`⌥`/`⇧` 显示和输入框仍留在 `shortcut_session.go`，未来平台只需实现自己的键码与显示层。
- 迁移测试覆盖修饰键先按/后按、单纯 Shift 拒绝、F1–F12 独立使用、F13–F20 需修饰键、方向键存储名、重复按键与修饰键减少；原生测试继续覆盖 glyph 显示。`go test ./internal/shortcut ./internal/native/macos ./internal/app` 通过。

### 8 · 面板与分组展示契约

- 删除 `internal/ui` 中与 `internal/presentation` 重复的 `GroupOption`、`HistoryDisplay`、`HistorySearchBehavior`、`HistoryPreviewBehavior`、`HistoryClickBehavior`。分组结果直接使用 `presentation.GroupOption`，面板密度直接使用 `presentation.PanelDisplay`，点击/搜索/预览行为合并到 `presentation.PanelBehavior`（新增 `Paste` 字段供 UI 决定是否粘贴；原生面板忽略该字段）。
- `HistoryPanelOptions` 只保留 `Behavior presentation.PanelBehavior` 与 `Display presentation.PanelDisplay`，app 的设置快照与 UI props 不再在两层间逐字段搬运。数据字段值与事件名保持不变。
- `go test ./internal/ui ./internal/app ./internal/native/macos` 通过；面板行为测试覆盖每次 props 刷新都跟随设置，设置显示测试覆盖密度钳制和点击模式。未改变原生绘制或布局。

### 9 · 历史列表视图模型

- 将 `HistoryItem`、`HistoryPage`、`HistoryQuery`、`HistoryPreview`、`HistoryPanelOptions`、`HistoryOpenBehavior` 从 `internal/ui` 移到 `internal/presentation`；`internal/app` 的历史模型与查询测试直接使用公共类型，不再依赖 UI 包的数据定义。
- 将 `historyRowAt`/`historyRows`、标题预览拆分、相对时间、类型标签、文件标题、打开选择和隐藏判定等纯展示逻辑迁到 `internal/presentation/history_view.go`。UI 包只保留 `HistoryModel` 接口、面板状态与 AppKit/NSGo 视图绑定，行转换可以供未来 renderer 复用。
- `HistoryModel` 接口仍由消费方 `internal/ui` 定义，app 隐式实现；没有为了跨平台增加平台总接口。新增 presentation 测试覆盖时间桶、标题/预览拆分、类型标签、文件标题、打开选择与隐藏规则；`go test ./internal/presentation ./internal/ui ./internal/app` 与全仓测试通过。

### 10 · 应用元数据契约

- `macos.RunningApp` 改为 `sourceapp.AppInfo`：Bundle ID、名称、路径是应用发现与权限注册表的公共输入，不属于 AppKit 桥接实现。`macos.RunningApps`/`ResolveApp` 返回公共类型，app 的 `appRegistry` 函数字段和测试不再引用 macOS 包的数据定义。
- 应用枚举、NSWorkspace 图标、bundle 解析仍在 `internal/native/macos`；`sourceapp` 继续只定义权限词汇、默认策略与应用身份数据，不依赖平台包。
- `go test ./internal/sourceapp ./internal/native/macos ./internal/app` 通过；当前仅验证 macOS，未来平台实现应用发现时返回同一 `AppInfo` 即可复用注册表逻辑。

### 11 · 字节大小展示

- `formatBytes` 只是 1024 进制、`KB/MB/GB` 大写单位的展示规则，已从 `internal/app` 移到 `presentation.FormatBytes`；文件条目、历史预览、备份结果和托盘存储提示共用同一实现，未来平台 renderer 不需要再复制格式化逻辑。
- 输出格式和边界值保持不变（小于 1024 用 `B`，其余保留一位小数）；测试随实现迁到 `internal/presentation`，`go test ./internal/presentation ./internal/app` 通过。
