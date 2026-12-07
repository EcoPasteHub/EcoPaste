# 原生消息提示系统

## 调研与设计（2026-12-07，编码前）

目标：以一套 AppKit 消息组件取代历史面板/设置页底部的错误占位和被动结果弹窗，覆盖成功、错误、警告、信息、加载。需要决策的确认、权限引导、密码与文件选择继续使用原生对话框。

### 官方参考

| 参考 | 已核实的能力与取舍 |
| --- | --- |
| [Raycast Toast API](https://developers.raycast.com/api-reference/feedback/toast) / [HUD](https://developers.raycast.com/api-reference/feedback/hud) | 可变 Toast 支持 Animated 原地转 Success/Failure；HUD 提供隐藏窗口时的反馈。采用操作句柄与无焦点 HUD，不复制其私有界面实现。 |
| [Sonner 源码](https://github.com/emilkowalski/sonner/blob/main/src/index.tsx) / [文档](https://sonner.emilkowal.ski/) | 稳定 ID 更新、加载常驻、有限可见数、暂停倒计时、退出后再移除。采用这些生命周期规则；窄面板不使用 Web 的大幅滑动、拖拽与展开卡堆。 |
| [shadcn Sonner](https://ui.shadcn.com/docs/components/radix/sonner) / [源码](https://github.com/shadcn-ui/ui/blob/main/apps/v4/registry/new-york-v4/ui/sonner.tsx) | 主题适配集中处理图标与表面 tokens，生命周期复用 Sonner。采用语义内容与单一原生视觉实现分离。 |
| [Linear](https://linear.app/now) | 产品视觉参考：辅助反馈克制、柔和边框、一致的间距和层级。不推断其未公开的 Toast 状态或动画实现。 |
| [Hapigo](https://www.hapigo.com/) | 菜单栏应用的轻量悬浮反馈可作为视觉参考；未找到可验证的公开 Toast 实现。 |
| [NSGo v0.4.0 Manager](https://github.com/nsgo-dev/nsgo/blob/v0.4.0/base/toast/manager.go) / [官方 Toaster](https://github.com/nsgo-dev/nsgo/blob/v0.4.0/ui/toast.go) | 当前依赖已提供无渲染、无定时器的 `base/toast.Manager`，覆盖队列、优先级、合并、暂停与进入/显示/退出。复用 Manager，AppKit 自己渲染；不引入第三方依赖，不使用通用 `ui.Toasts` 替代原生控件。 |
| [NSVisualEffectView](https://developer.apple.com/documentation/appkit/nsvisualeffectview) / [NSProgressIndicator](https://developer.apple.com/documentation/appkit/nsprogressindicator) / [辅助功能显示设置](https://developer.apple.com/documentation/appkit/nsworkspace/accessibilitydisplayshouldreducemotion) | 材质视图不覆写绘制；边框由独立视图绘制。加载用原生 spinner；尊重减少动态效果、减少透明度与 VoiceOver。 |

Raycast、Hapigo 和 Linear 在本次仅作为官方 API/产品设计参考，不能把它们的产品实现称为开源；源码层面的实现依据来自 Sonner、shadcn 和 NSGo。

### 视觉与交互方案

- 中性系统材质卡片，12pt 圆角、14pt 内边距；13pt 主文案、12pt 辅助说明，状态图标只做局部语义强调；设置窗口展示图标沿用 Kubai，关闭按钮使用系统符号，加载使用 `NSProgressIndicator`。
- 历史面板底部居中，位于条数 footer 上方；设置窗口底部居中，避免遮挡顶部导航与搜索。每个窗口拥有独立消息队列，最多两条完整可见，其余排队，队列总数受限。
- 托盘操作或触发窗口已经隐藏时，用当前屏幕安全区域内的非激活 HUD，不唤起剪贴板、不改变 key window。消息句柄保持原操作归属，结果不能由其他窗口的后续操作覆盖。
- success/info 默认约 4 秒，warning/error 更长，loading 常驻直到更新/关闭；hover、键盘焦点、不可见窗口暂停倒计时，排队阶段不计时。所有状态可手动关闭。
- 相同 ID 更新现有消息、重新计时；无 ID 的相同状态/文案合并并显示重复次数。异步操作保留自己的句柄，加载原地转结果；手动关闭后，迟到结果不使消息复活。
- 出现/退出使用短距离位移和透明度变化；原地状态更新轻量淡入。统一复用 `transition.go` 帧驱动，不新增独立动画计时器；生命周期检查只在需要时运行。减少动态效果时立即完成过渡。
- 文案自动换行并限制卡片高度，完整说明可通过原生 tooltip 与辅助功能读取；禁止使用剪贴板原文作为提示标题或去重键。

### 组件与迁移边界

- 统一原生 API：`ShowNotice(Notice) *NoticeHandle`、`handle.Update(Notice)`、`handle.Dismiss()`；`Notice` 只包含 ID、语义状态、标题、说明与可选显示时长。
- 视图内调用使用同一 `notice` native command，显式绑定历史面板/设置窗口 host；业务服务调用共享入口并选择当前可见窗口或 HUD。
- 所有 Manager/视图/句柄变更集中到 AppKit 主线程；窗口销毁时清理 manager、卡片、spinner、tracking 与 transition；共享观察器和 HUD 在应用退出时释放。
- 迁移：历史加载/行操作/分组/备注错误，设置保存与快捷键错误，诊断复制，备份导出/合并/覆盖导入，托盘目录/日志/空间/清理/读取操作，更新检查。保留列表本身的分页 loading 与条数，避免每次搜索都显示 Toast。
- 数据目录变更提供进行中反馈；完成后沿现有流程重启，不能把原来的阻塞消息直接替成一闪即逝的结果提示。

## 实现与验证

### 实际实现

- `internal/native/macos/notice*.go` 按公共 API、队列、布局、原生事件和卡片视图拆分。复用当前固定的 NSGo v0.4.0 `base/toast.Manager`，没有新增依赖或修改依赖版本。
- 队列上限 16 条，最多两张卡片；短窗口自动降为一张。退出中的卡片也占用物理展示槽，避免连续关闭时遮挡搜索区域。超限时淘汰等待项，不挤走用户正在阅读的卡片。
- 同 ID 替换并使旧句柄失效；无 ID 的相同消息合并次数。加载句柄支持原地更新；手动关闭、窗口销毁和应用关闭分别处理，退出前创建的句柄不能在新生命周期中复活。窗口隐藏或关闭后仍有效的异步结果转入 HUD。
- 只有需要推进生命周期时才启用共享 20Hz `NSTimer`；悬停、窗口隐藏或失焦暂停寿命，键盘焦点移出后恢复。卡片动画与关闭按钮复用现有 Transition，销毁时停止 spinner、tracking 与过渡并释放原生引用。
- HUD 使用非激活、不能成为 key/main 的原生 `NSPanel`，首次显示时选定鼠标所在屏幕，连续操作期间不随鼠标跨屏跳动。减少透明度实时切换为不透明系统背景，减少动态效果立即完成过渡；辅助功能提供完整文案与公告。
- 设置页检查更新先通过 `Scope.Post` 回到图线程，再读取 Scope 上下文并请求更新，避免 worker 直接访问动态图状态。

### 迁移结果

| 场景 | 当前反馈 |
| --- | --- |
| 历史加载、复制/粘贴、拖出、备注、分组和清理 | 错误统一消息；显式复制且面板保留、备注及分组完成提供成功反馈；分页 loading 仍归列表管理 |
| 设置保存、快捷键与重置 | 原生消息；失败回滚原生控件，取消或视图销毁不再发布迟到结果 |
| 诊断复制、项目链接 | 成功/错误使用同一窗口 host，不再保留独立页脚提示 |
| 备份导出、合并与覆盖导入 | loading 句柄转成功/警告/错误；取消关闭提示；覆盖导入完成后按现有流程重启 |
| 托盘目录、日志、空间统计、手动读取、缓存清理 | 同一 API 选择可见窗口或 HUD；耗时统计/清理移至 worker |
| 数据目录迁移与恢复 | 进行中反馈；完成后重启，不用短暂结果消息阻塞或延误重启 |
| 检查更新 | loading 原地更新；Sparkle 已显示原生界面时关闭消息；下载确认继续使用原生对话框 |

旧的 `ShowMessage` 被动结果弹窗入口、面板错误 footer 和设置错误/诊断 footer 已移除。确认、权限引导、密码、文件选择等需要用户决策的原生交互保留。

### 自动检查与原生测试（2026-12-07）

- 全部 Go 文件 `gofmt -l` 无输出，`git diff --check`、`CGO_ENABLED=0 go vet ./...`、`CGO_ENABLED=0 go test ./... -count=1 -timeout=90s`、`go test -race ./... -count=1 -timeout=120s` 通过。
- 使用与依赖一致的 CLI：`CGO_ENABLED=0 go run github.com/nsgo-dev/nsgo/cmd/nsgo@v0.4.0 check cmd/ecopaste` 与 `test cmd/ecopaste` 通过；后者没有独立 NSGo 测试场景（0 passed/failed/skipped），不作为 UI 交互通过依据。
- 独立开发身份构建通过：`CGO_ENABLED=0 go run github.com/nsgo-dev/nsgo/cmd/nsgo@v0.4.0 build -id com.ayangweb.eco-paste.dev -output build/dev cmd/ecopaste`。
- 原生测试覆盖五种状态、重复合并、同 ID 更新、加载完成、手动关闭、迟到结果、队列上限和计时暂停；实际 AppKit frame 覆盖窄/短窗口、长中文/英文、设置窗口非 flipped 根视图与快速退出堆叠。
- 生命周期测试检查卡片引用、spinner、共享按钮 target、Transition、计时器、观察器、HUD 清理和关闭周期隔离；减少动态效果/透明度通过测试进程内注入验证，不修改系统设置。UI/app 测试覆盖取消、销毁、设置回滚与备份重启回调边界。
- 用合成数据生成并检查五种状态的深浅色 AppKit 位图，核对图标、文字、按钮和布局；位图缓存不能验证窗口合成后的真实毛玻璃效果。

### 仍需人工验收

自动化和开发构建已通过；未将以下项目记为已通过：真实多屏/Spaces、窗口合成材质、VoiceOver 实际播报与键盘遍历、跨应用粘贴和托盘/快捷键完整回归，以及真实文件选择、备份导入导出和重启流程。应使用独立开发身份与临时数据完成这些验收，不以合成 AppKit 测试替代真实操作。
