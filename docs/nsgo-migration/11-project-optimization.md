# 11 · 全项目逐模块检查与优化（2026-12-08）

## 范围与执行顺序

本轮以 `1c80859a` 为起点，保持功能、交互、数据格式与依赖边界不变。按问题影响与证据排序，每个模块完成验证后独立提交、推送，再进入下一个模块。测试只使用合成内容、临时目录和开发身份。

| 顺序 | 模块 | 依据与处理范围 | 状态 |
| --- | --- | --- | --- |
| 1 | 原生预览生命周期 | R-51：关闭动画期间 `isShown` 不能表示可以重用，旧回调可能清除重开的内容 | 已验证 |
| 2 | 剪贴板原生对象 | watcher 后台线程创建 autoreleased AppKit 对象，采用 NSGo 官方线程绑定与释放池 | 已验证 |
| 3 | 应用退出生命周期 | R-52：图退出 handler 同步等待正在等待图的 AppKit 主线程 | 待处理 |
| 4 | 存储扫描与清理 | 用量统计与资源遍历未接收调用方取消；目标目录判空枚举全部条目 | 待处理 |
| 5 | 数据目录复制 | 每个文件重复分配 IO 缓冲，可按一次迁移复用 | 待处理 |
| 6 | 设置刷新 | `model.Load()` 在图线程执行数据库、应用与文件读取，需保留异步操作的发布顺序 | 待评估 |
| 7 | 依赖能力 | 全部直接/间接依赖版本、官方 API 与漏洞检查；BLAKE3 v0.3.0 的 arm64 实现值得实测 | 调研中 |

检查覆盖 `app`、`ui`、`native/macos`、`clipboard`、`database`、`backup`、`storage`、`logging`、`settings`、`i18n`、`update`、菜单/快捷键/粘贴入口与构建配置。基线 `CGO_ENABLED=0 go test -count=1 ./...` 通过；预览重开测试本机单独重复 15 次也通过，但历史 CI 失败与代码中的回调竞争仍需修复。

暂不改动的项目：备份已有流式 ZIP、共享复制缓冲与原地认证加解密；ZIP 全路径排序维护现有归档顺序。日志队列与定时任务已有 owner/退出路径，脱敏正则权衡已记录。设置快照复制用于隔离可变切片，不删除。纯常量文件不为行数拆分。数据库分页索引需先衡量写入与存储成本，不能仅凭缺少索引直接改初始 schema。

数据库排序索引已在隔离副本实测：5 万条历史增加 `(is_pinned DESC, updated_at DESC, created_at DESC)` 索引，默认首页从 26.358ms 降为 0.981ms、深页从 133.035ms 降为 35.150ms，但会改变 `created_at` 并列时的实际结果顺序；500 次复用写入从 6.055ms 增为 11.515ms，数据库增加约 3.13MB。本轮要求严格保持行为，故保留现有 schema 与查询，不通过强制忽略索引或另定并列排序规避这一取舍。

## 1. 预览关闭与重开仲裁

`NSPopover` 在关闭动画中仍可能报告 `isShown`。过去立即重开会只更新 `positioningRect`；随后旧 `popoverDidClose` 清空新内容并发送 `hidePreview`。

现在通过原生 `popoverWillClose` / `popoverDidClose` 记录关闭阶段，在关闭期间合并重开请求，完成后展示最新内容；如果期间再次关闭则取消重开。内容在动画结束前保留，离屏暂隐继续保留当前会话，真正关闭后按原有路径释放。没有增加 timer、轮询、依赖或另一套动画。

回归包含程序关闭后重开、原生关闭后连续替换内容、重开后再取消、自然动画结束释放，以及已有锚点、滚动、富文本和图片资源测试。真实运行循环回归与手动 delegate 边界测试分别保留，不把后者计作动画完成。

动画回归按 10ms 的运行循环片段等待关闭完成，最多 1 秒；原有单次 `runUntilDate(0.5)` 不能可靠地推进 AppKit 的完整动画事务，不能把其本机通过视为关闭已经完成。三类重开/取消回归与全部 `TestPreview*` 连续 5 轮通过。

模块验证：全部 Go 格式、`git diff --check`、全项目 vet / staticcheck / Go 测试 / race 通过；固定 NSGo v0.5.0 的 check / test / 开发构建通过。NSGo test 为 0 个独立场景。使用独立开发 Bundle ID、临时 `ECOPASTE_HOME` 和四条合成历史，界面操作验证短/长文本预览、Esc 关闭、重新打开、方向键切换 HTML / RTF，未操作真实历史或剪贴板。自动化输入不等同于物理键鼠、多屏或跨应用粘贴。退出该开发实例复现 R-52 的 OnQuit 超时，按后续生命周期模块处理。

## 2. 后台原生对象释放

剪贴板 watcher 的轮询、读取与采集反馈运行在后台 goroutine；NSGo 图线程和备份 worker 也会读取应用版本、系统语言。此前这些入口直接调用 Foundation / AppKit，`nsString`、剪贴板 NSData / NSArray、文件 NSURL 及转换图片产生的 autoreleased 对象没有明确的局部释放池。Go GC 不负责释放这类原生对象，后台 OS 线程也不具备 AppKit 主运行循环每轮排空释放池的保证。

直接采用当前固定依赖 NSGo v0.5.0 的 [`apple.WithAutoreleasePool`](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/apple/apple_darwin.go)，不自建线程锁定或 pool push/pop。官方[实现](https://github.com/nsgo-dev/nsgo/blob/v0.5.0/internal/platform/apple/system.go)在一次回调期间锁定 OS 线程，并在返回或 panic 退出时排空池、解锁线程。各同步公开入口分别包裹原生操作，不调度到主线程、不引入异步回调，维持 watcher 读取前后 `changeCount` 仲裁与来源应用读取的现有顺序。

| 入口 | 池内操作与返回值所有权 |
| --- | --- |
| `PasteboardChangeCount` | 取得通用 pasteboard 并复制计数值；没有原生对象返回调用方 |
| `ReadPasteboard` | 读取全部表示、TIFF 转 PNG、文件 URL 解析；文本由 `goString`、图片由 `dataBytes`、文件路径由 Go 字符串复制后返回 |
| `WritePasteboard` | 文本、富文本、PNG、文件数组及原生 item 的创建与同步写入；沿用 item 的明确 release 和现有错误路径 |
| `FrontmostApp` | 保持同步获取，bundle ID 与名称复制为 Go 字符串 |
| `PlayCopySound` | 保持停止后播放的顺序；局部临时对象排空，`soundNamed:` 缓存拥有的声音对象不随池释放 |
| `AppVersion` / `PreferredLanguage` | 保持 bundle/defaults 查询与语言回退顺序；只返回复制后的 Go 字符串 |

新增生命周期回归只使用唯一命名的私有 `NSPasteboard`、合成原生对象与进程内 getter 替换，并用 defer 还原；不读写真实剪贴板、用户默认设置或播放声音。getter 在生产入口的释放池内创建 autorelease 哨兵，真实 `dealloc` 回调验证该临时对象在入口返回前、创建它的同一线程上销毁。测试另设外层 fixture 池，能区分“入口及时释放”和“仅在测试收尾释放”。通过 `go test -overlay` 临时使用修改前源码时，剪贴板读 / 写 / 计数、应用元数据、无前台应用及声音入口均因临时对象仍存活而失败；工作区实现不受 overlay 影响。

私有 pasteboard 往返覆盖纯文本、HTML / RTF 与纯文本回退、PNG、文件路径、空内容清除、TIFF 转 PNG，以及 `writeObjects:` 失败；读取结果在原生内容清除后仍保持不变。合成缓存声音验证仍按 stop / play 顺序调用，且缓存拥有的对象保持存活。定向测试普通模式连续 10 轮通过，race 模式 1 轮通过。模块提交前，全部 Go 格式、`git diff --check`、全项目 vet / staticcheck / Go 测试 / race，以及固定 NSGo v0.5.0 的 check / test / 开发构建通过；NSGo test 为 0 个独立场景。本项没有人工跨应用粘贴或长期驻留内存曲线验收。
