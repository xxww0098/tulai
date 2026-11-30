# 发布 tulai 0.1.45

当前桌面端版本是 **0.1.45**，标签 **`v0.1.45`**。受管浏览器页面脚本与下载助手已随桌面端内置嵌入，不再单独发布外部浏览器扩展。

## 0.1.45

修复 Windows 受管浏览器账号资料占用报错（`exitCode=21`）与验证面板展示并新增重试入口；豆包、千问、千问国际与即梦改为保存管线内默认在线去水印并支持即梦自动开启官方去水印与本地水印修复；完成服务商单一真源、统一 DTO/配置键与前后端架构契约加固。完整更新说明见 [CHANGELOG.md](../CHANGELOG.md)。

## 0.1.44

修复 Windows x64 上 Fingerprint 内核下载并校验成功后，启用运行目录时出现的 `Access is denied` 错误。已安装的内核可离线复用。

## 0.1.43

新增 **即梦**（`jimeng.jianying.com`）服务商支持（独立工作区、`Seedream 4.7` 工具栏自动配置、最多 6 张批量洗图、实时积分同步与发图前余额精算、无水印原图解析及全画幅本地去水印）；新增多平台网页原生输出规格（比例与分辨率）动态探测、本地缓存与工作台一键刷新；新增豆包生图静默降级纯文本（`flow.agent.shell`）识别、「生图受限」自动换号停跑与「浏览器」页手动生图能力实测，并加固豆包限流与 Gemini 刷新时间解析；受管指纹浏览器核心迁移至直连 Go 模块 `realbrowser/fingerprintkernel`（`v0.0.1`），统一 `.browserkernel.json` 指纹持久化并改为内核更新预览确认制；全面加固 Windows / macOS / Linux 应用内自动更新、防竞态状态机与失败回滚。完整更新说明见 [CHANGELOG.md](../CHANGELOG.md)。

## 0.1.42

新增 Google **Gemini**（`gemini.google.com/app`）服务商支持（独立工作区、自动切入「制作图片」模式、5 档原生宽高比、`=s0` 全分辨率原图拉取与历史对话清理）；新增豆包、千问、Gemini 账号实时额度/会员套餐与限流状态同步；受管指纹浏览器内核下载、校验、版本切换与进程托管抽离至独立共享模块 `realbrowser/browserkernel`（`v0.1.0`），移除 `chromedp` 依赖并支持内核检查更新与在线升级；新增单账号指纹参数设置弹窗（语言、时区、窗口尺寸与网页外观），并优化洗图结果区与图片编辑全宽胶片栏布局。完整更新说明见 [CHANGELOG.md](../CHANGELOG.md)。

## 0.1.41

全面优化更新下载进度条（分阶段展示获取校验、测速选源、分段下载、SHA-256 校验、准备安装与任务等待，支持不确定滑动态、实时百分比、单调平滑速率、预计剩余时间、来源标签、随时取消、侧边栏迷你进度条及 `tulai update` 终端进度条）；加固豆包/千问/千问国际图像模式进入与发送前终检防线，修复千问参考图比例锁死卡顿与显式比例失败、会员专属卡片 120 秒死等及千问国际推荐面板遮挡，合并轮询 CDP 往返，大幅提升生图提交速度与稳定性。完整更新说明见 [CHANGELOG.md](../CHANGELOG.md)。

## 0.1.40

提示词与输出尺寸解耦（提示词不再包含或注入尺寸/比例）；输出尺寸收口为网页端原生支持的 7 个比例与原比例/自动比例，移除自定义像素尺寸与保存期二次缩放/裁剪，并在生图过程中锁定不可变更；修复千问国际/千问/豆包冷加载模式重置导致比例点击失败的竞态问题；内置「豆包洗图」模板重命名为「洗图」。完整更新说明见 [CHANGELOG.md](../CHANGELOG.md)。

## 0.1.39

桌面端架构迁移至 MyGo v0.10.0（React 19 前端 + 单协程 Actor IPC + `tulaimedia` 本地媒体协议）；受管浏览器统一迁移至项目托管的 Fingerprint（`fingerprint-chromium`，私有 CDP 管道与隔离世界页面桥），移除 Camoufox、Chrome for Testing、外部扩展桥及 Antigravity / ChatGPT；新增「千问国际」平台、自由生图文生图/图生图独立草稿与原生比例菜单、洗图画质校验、账号聊天历史批量清理与自动删除、下载浏览器书签栏、三栏暗房图片编辑及多源并发分段自动更新。完整更新说明见 [CHANGELOG.md](../CHANGELOG.md)。

## 0.1.38

全面重构全部 8 个桌面页面的响应式自动拉伸布局与可自动折叠深色侧边栏；参考素材、待洗与已完成画廊及去重/编辑页改为紧凑缩略图并支持全局悬停大图预览；新增拟人化洗图工位「小白洗图君」动画与暂停开关；已完成图片支持单张或批量放回待洗队列二次清洗及一键撤销。完整更新说明见 [CHANGELOG.md](../CHANGELOG.md)。

## 0.1.37

重整图片生成工作台，分区展示待洗、账号加工和已完成结果，支持清空已洗素材及折叠提示词。豆包默认词强化单幅主画提取、去框、二维重绘和满幅输出；改进过期账号提示及下载内存开销。升级桌面端运行时版本并附带第三方许可证声明 `THIRD_PARTY_NOTICES.txt`。完整更新说明见 [CHANGELOG.md](../CHANGELOG.md)。

## 0.1.36

修复桌面端「开始洗图」把所有豆包原图都标为单独发送的问题。Camoufox 实站验证中，11 张原图按 10 张和 1 张发送并全部保存。完整更新说明见 [CHANGELOG.md](../CHANGELOG.md)。

## 0.1.35

豆包的 Camoufox 和 Chrome 账号都按相同提示词每 10 张原图发一条消息，最后一批发送剩余图片。Chrome 会核对本轮附件与结果的对应关系后按原图名保存。完整更新说明见 [CHANGELOG.md](../CHANGELOG.md)。

## 0.1.34

桌面端架构升级。网页账号可在创建时选择受管 Camoufox 或 Chrome CDP。旧版安装用户请退出 tulai，下载对应架构的 Windows 安装器并安装到原目录。便携版可使用应用内更新。完整更新说明见 [CHANGELOG.md](../CHANGELOG.md)。

## 0.1.33

豆包批量洗图可以在临时地址切换为正式地址后继续补取结果，并校验结果与本轮附件的对应关系。页面桥扩展更新至 0.3.23。完整更新说明见 [CHANGELOG.md](../CHANGELOG.md)。

## 0.1.32

豆包多图洗图可按附件引用从原对话补取已生成的结果。整批等待超时后，同一账号后续的新批次会缩小，完整成功后逐步恢复。页面桥扩展更新至 0.3.22。完整更新说明见 [CHANGELOG.md](../CHANGELOG.md)。

## 0.1.31

网页图片下载支持提交专用浏览器中已打开的页面，专用浏览器及其图片下载使用直连。改进 Pinterest 搜索结果、Behance 作品、Flickr 相册和图虫作品的采集。Windows 便携版更新改进启动确认和旧程序备份清理。完整更新说明见 [CHANGELOG.md](../CHANGELOG.md)。

## 0.1.30

受管 Camoufox 关闭 Canvas 随机占位图并清除旧资料里的 Canvas 提取保护偏好，网页从 Canvas 导出的图（验证码、滑块图、预览）可以正常显示。启动账号浏览器不再为读取显卡多开一个 Firefox 探测进程，首次启动固定屏蔽 WebGPU。另外修复并发名额占满时后发任务先跑的顺序问题。页面桥扩展仍为 0.3.21。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.29

加速 Camoufox 首次安装下载：内核安装自动在多个 GitHub 加速镜像与直连源之间测速选优，支持 HTTP Range 的源使用 6 路并发分段下载与断点容错切换，不支持 Range 的镜像在断流或低速时通过备用 Range 源续传，下载仍强制校验固定 SHA-256；Node 启动环境与 npm 依赖增加响应超时和低速切换至 `npmmirror`。页面桥扩展仍为 0.3.21。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.28

修复 Camoufox 内核已下载却一直报「安装失败：准备 Camoufox 失败: exit status 1」、重试也没有进展的问题：安装前清理缺少 camoufox.exe 的残缺内核目录，启动失败时自动重新下载一次内核，仍失败则提示安全软件白名单路径；内核安装失败时把完整输出写入 `runtime/camoufox/install-error.log`。页面桥扩展仍为 0.3.21。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.27

新增全局「生图时显示浏览器窗口」选项（默认关闭），支持在有窗口的 Camoufox 中运行任务且 Windows 下启动和执行不抢当前窗口焦点；无头账号点「去处理」或「独立窗口」时改用有窗口浏览器打开以便处理验证码。页面桥扩展更新至 0.3.21。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.26

修复全新安装 Windows 版时首次安装 Camoufox 报错「内置启动环境版本或依赖锁不匹配」的问题，并在打包流水线中增加内置运行环境包校验。页面桥扩展仍为 0.3.20。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.25

适配豆包新版「图像生成」技能栏，写入提示词时保留已选技能；改进版权和审核拒绝提示，修复审核拆批、改写及换号重试的页面桥发送记录冲突。页面桥扩展更新至 0.3.20。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.24

更新工作台和工具页面布局，改进 Camoufox 指纹冲突检查、同平台账号共用出口提醒、页面桥及下载采集。页面桥扩展更新至 0.3.19。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.23

修复 Windows 安装版签名更新后“已安装的应用”仍显示旧版本：从旧版升级后，重新打开新版即可校正已有登记，后续签名更新完成时同步版本号。只更新指向当前安装目录的登记。页面桥扩展仍为 0.3.18。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.22

结果区优先显示运行中和待处理项，已完成结果收进面板并支持悬停预览；洗图指令和开始操作合并布局。豆包账号额度全部用完时等待已派发批次结束，然后停止剩余任务。顶栏新增可筛选、搜索、复制和导出的悬浮运行日志。已解码且稳定的豆包结果缩短收工等待，缩略图和未完成批次仍保留较长等待；任务状态按界面帧合并保存，日志增加本机各阶段耗时。页面桥扩展更新至 0.3.18。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.21

Windows 更新改为先写临时副本再替换，替换失败会重试并保留上一版；新程序要写出 `.started` 标记才算启动成功，没起来就回滚重开，静默安装结束后自动打开程序。更新助手改用隐藏控制台窗口启动系统自带的 PowerShell，减少「点了更新没反应」。安装目录不可写时回退安装器更新，Windows 更新后可直接「现在重启」。关闭程序时先停止任务再关会话和配置库。任务会记下实际执行账号、开始时间和耗时；结果区按工作账号分组并显示统计与耗时，没派发就被停止的项不再算进结果。豆包洗图批次允许少返回（按源图关联保存），整批审核失败时自动拆半重试，上次审核失败的源图单独发送。页面桥扩展更新至 0.3.17。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.20

豆包多图批次不再只出一部分图就收工：有实图但张数少于本批附件数时滚动到底部唤醒懒加载，并把收工窗口按任务剩余时间放宽到最多 15 秒，结果里还有没换成实图的图片卡时最多再等 15 秒。「图像生成」入口识别加入技能栏按钮文字、`skill-item` 和已展开的菜单，找不到时先点一次「更多」，只剩登录按钮时提示先登录。失败换号记住刚失败的账号，避免原账号忙时立刻弹回去；换号待办不计额度、不加发送间隔，运行日志显示实际执行的账号。手动关掉账号窗口按正常停止处理。千问审核提示去掉重复前缀。页面桥扩展更新至 0.3.16。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.19

新增「裂变图片」模式：一张母图按四个方向分别生成，结果用 pHash 检查相似度，超过 60% 的图片标记「需核对」并可单独重新生成。批量洗图新增风格预设；洗图会话逐张记录已洗和未洗，重新打开或恢复历史后「继续洗图」只发送未洗成功的图片，失败和中断的可重试；原图图库可多选、拖入并「清除已洗」。提示词库内置模板只保留「豆包洗图」。每日上限可按供应商分别设置。Windows x64 的安装包和免安装程序内置 Node、Camoufox 启动库和微软签名的 VC 运行库，首次准备不再下载 Node；Camoufox 安装使用跨进程锁，并处理部分系统上的 mozglue 清单问题。运行日志改为单行格式。界面去掉窗口菜单栏、顶栏重复的「tulai」品牌和无账号黄条。页面桥扩展仍为 0.3.15。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.18

复用查看面板预装的账号浏览器，不再每批关闭重开；无头绑定浏览器空闲 15 分钟后才自动关闭。Camoufox GPU 探测结果落盘缓存，启动导航只等页面提交。停止批量任务后把剩余「跳过」项收成每个平台一条汇总。页面桥扩展仍为 0.3.15。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.17

豆包发送前重新确认「图像生成」模式：图生图上传源图后页面可能重绘输入区、丢失已选技能，发送前未选中会先补点再写词发送；文生图已选中时不重复点击。内置「豆包洗图」提示词把重绘强度调整为 0.7。页面桥扩展仍为 0.3.15。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.16

修复窗口手动拖矮后洗图页底部内容被裁掉、无法滚动的问题：左栏输入区改为窗口不够高时自己滚动，开始卡片和保存路径行始终完整露出，运行日志自动让出最小高度。页面桥扩展仍为 0.3.15。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.15

修复直连或被劫持网络下 Camoufox 安装失败：GitHub 接口返回 404（如 DNS 污染）或彻底无法访问时，安装改用官方固定版本的备用下载地址并校验完整性，不再被启动器备用仓库的 404 误导。页面桥扩展仍为 0.3.14。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.14

改进 Camoufox 渲染连续性，隔离外部指纹配置，并在代理配置无效时明确报错。整理项目首页和使用指南。本版继续只发布 Windows 安装包，页面桥扩展仍为 0.3.14。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.13

修复发送未确认后的重复尝试、历史任务恢复与工作区记录覆盖，支持中断任务核对后重新生成。改进浏览器启动取消、ChatGPT 多图结果获取，以及 Antigravity 额度查询的超时、凭据保存和身份隔离。本版继续只发布 Windows 安装包，页面桥扩展仍为 0.3.14。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.12

新增 ChatGPT 服务商，改进 Antigravity 的账号凭据与额度调度、豆包的图像模式和批次附件处理，并修复 Windows 下载保存及后台命令窗口。本版只发布 Windows 安装包，页面桥扩展更新至 0.3.14。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.11

更新提示改为右下角浮窗，改进繁忙账号页面的复用和观察。本版只发布 Windows 安装包。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.10

修复 GitHub 接口限流时 Camoufox 安装失败，备用下载仍会验证官方固定版本的完整性。

## 0.1.9

相对 0.1.8：账号环境改用 Camoufox，保留旧浏览器资料但需要重新登录；增加 Antigravity、图片下载和批量工具，并接入 MyGo 签名更新。完整更新说明见 [`CHANGELOG.md`](../CHANGELOG.md)。

## 0.1.8

相对已发布的 0.1.7。扩展仍是 0.3.10。

- **多账号车道（#50）**。出图页按账号显示实时状态：谁在出、今日额度和等待间隔。完成数写在出图步骤上，不和进度统计重复。
- **图标导航和左右布局（#52）**。左侧图标栏切换出图、浏览器、提示词和设置。出图页左边写步骤，右边是账号车道和结果；窗口窄于 900px 时回到单列。
- **设置页（#52）**。更新和验证码分成两张卡片。验证码选项用中文名，只有选中的后端才展开字段。

## 0.1.7

相对已发布的 0.1.6。页面桥扩展是 0.3.10。

- **自动并发（#46）**。同时出图的名额按当前可用账号数计算。不同浏览器里的页面桥扩展各自占一个名额，可以并行。
- **失败分类和风控默认（#47）**。失败自动分类，卡片上一句话加一个处理按钮。审核不通过时自动改写提示词，最多重试 2 次。发送间隔在设定值上下随机抖动。每个账号每天默认最多 20 次，到了上限自动换号。

## 0.1.6

相对已发布的 0.1.5。扩展仍是 0.3.9。

- **千问登录跳转、删除账号和真实 Edge 多账号（#44）**。千问从 tongyi.com 跳到 qianwen.com 不再被当成空白登录窗口。删除账号时清掉它的浏览器配置目录和页面桥配对。CI 增加真实 Edge 的多账号测试。

## 0.1.5

相对已发布的 0.1.4。扩展仍是 0.3.9。

- **全流程动画（#39）**。界面切换、向导步骤和进度用同一套过渡。
- **登录窗口不再停在空白页（#40）**。向导和工作台打开账号浏览器时，窗口进到豆包或千问的登录页，而不是 `about:blank`。
- **工作台三步流程和缩略图（#41）**。出图页按三步走，并显示真实缩略图。
- **插件随软件打包（#42）**。页面桥扩展打进桌面端。自己启动的浏览器会自动加载并配对；日常使用的 Chrome 或 Edge 在向导里按步骤安装。

## 0.1.4

技术 id 从 xbs 改成 tulai。Go 模块路径是 `github.com/xxww0098/tulai`，应用 id 是 `dev.tulai.app`。可执行文件、安装路径、发布附件名、`TULAI_*` 环境变量和数据目录 `<UserConfigDir>/tulai` 都用 tulai。页面桥扩展升到 0.3.8，配对地址是 `127.0.0.1:18764/tulai-pair`。

0.1.0 是第一次对外打安装包。0.1.1 带上 GitHub Releases 检查更新、只要提示词的文生图、缩短的开跑步骤，以及应用图标。0.1.2 相对 0.1.1：用户界面名改为「tulai」（技术 id 和可执行文件仍是 xbs）；网页方式去掉 ego lite，改为 Chrome 和 Edge；页面桥扩展加上 popup（扩展版本仍是 0.3.6）。0.1.0 的安装包里还没有「检查更新」，要先手动装上带这个入口的版本。

## 0.1.3 更新说明

相对已发布的 0.1.2。下面按合并进 `main` 的 pull request 写。

- **页面桥令牌（#28）**。浏览器页显示扩展令牌，可以复制，也可以重新生成。以前令牌只写在配置库里，弹出页没有地方可抄。
- **清掉残留的用户可见品牌（#29）**。标题栏、macOS 菜单、扩展弹出页和选项页、命令行帮助里还露着的 xbs 文案改掉。安装路径、可执行文件和发布附件名仍是 xbs。
- **产品名 tulai、更宽的界面、提示词、页面桥更稳（#30）**。窗口标题和菜单上的名字是 tulai。间距加大。内置提示词模板可以另存成自己的提示词。页面桥按心跳重连，界面能看到连接状态。
- **多账号轮换、自动配对、MyGo v0.6.4（#31）**。同一个平台可以挂多个免费账号。额度用尽、请求过于频繁、验证码或未登录时，这个账号冷却或标成已用尽，这一批改走下一个还能用的账号。已经点过发送、但不确定有没有送出的任务不会换号重发。桌面端生成令牌，扩展从本机 `127.0.0.1:18764/xbs-pair` 自己读走；自动对接失败时仍可复制令牌手动保存。构建用的 MyGo 从 v0.6.2 升到 v0.6.4。产品版本不跟工具版本走。
- **自动找浏览器，没有就下载（#32）**。网页方式先用本机已安装的 Chrome、Edge 或 Chromium。都没有时，向导里可以下载 Chrome for Testing。内置浏览器不打进安装包。以前保存的 ego lite 会在打开时改成系统默认浏览器。
- **首次设置向导（#33）**。第一次打开，或还没有可用账号时，先确认浏览器、勾选豆包或千问，并弹出登录页。扫码登录后进入主界面。完成状态写在配置库里。右上角「设置向导」可以再打开，用来多加一个账号。
- **一键出图（#34）**。出图页收成拖图、提示词和「开始出图」。平台、模式、提示词、管理浏览器和开始在同一屏。
- **登录检测和自动恢复（#35）**。掉线、浏览器崩溃或页面卡住时自动恢复，工作台写出提示。账号退出登录会提示重新扫码；在列表里点「恢复选中」后回到轮换。
- **自动更新（#36）**。启动时以及之后大约每 6 小时静默检查，设置里的「自动检查更新」默认开着。有新版本时显示横幅「发现新版本 x.y.z」，可以「立即更新」「稍后」或「跳过此版本」。按当前系统选择安装包，用发布里的 `SHA256SUMS` 校验。GitHub 连不上时再试镜像前缀。出图任务还在跑时不打断，结束后再装。新程序起不来会回到上一版。页面桥扩展不随桌面端更新。

## 版本号

| 东西 | 当前版本 | 写在哪 | 作用 |
|---|---|---|---|
| 桌面端 | `0.1.45` | 根目录 `mygo.json` 的 `version` 和 `cmd/tulai/version.go` 的 `ProductVersion` | 安装包文件名、系统版本信息和应用内版本。`TestProductVersionMatchesConfig` 检查两处版本是否一致。 |
| Go 模块 | `v0.1.45` | git 标签，模块路径为 `github.com/xxww0098/tulai` | 推送标签后，该标签即为模块版本。 |

## 流水线

`.github/workflows/ci.yml`：

- 指纹核心模块 `github.com/xxww0098/realbrowser/fingerprintkernel` 通过标准 Go Modules（`go.mod` / `go.sum`）与 `actions/setup-go` 直接拉取和缓存，不再单独检出 `realbrowser` 仓库、使用 `go work` 或配置额外令牌/变量；升级指纹核心版本时在本地运行 `go get github.com/xxww0098/realbrowser/fingerprintkernel` 并提交 `go.mod` / `go.sum`。内核单测在 RealBrowser 运行，图来 CI 验证项目集成与打包。
- pull request 和 `main`：在 Linux 运行 `go test ./... -short -race -timeout 20m`、`go vet ./...`、`go build ./cmd/...`，校验 `go tool mygo generate` 无绑定漂移（`git diff --exit-code frontend/src/mygo.ts`）以及 `bun run --cwd frontend typecheck` / `bun run --cwd frontend test` / `bun run --cwd frontend build`，运行指纹策略测试（`node --test internal/fingerprint/driver/*.test.mjs`）、内置脚本测试与发布脚本测试（`bash scripts/check-release-ci.test.sh` 等）；在 Windows 原生测试浏览器、运行环境、下载与更新器；另跑 Fingerprint 集成测试，并打出 Windows 安装包。浏览器基础测试与策略测试分开并行；`main` 测试 Windows 浏览器，pull request 额外测试 macOS Apple Silicon。产物在 Actions 的 artifacts 里保留 14 天。
- 标签 `v*` 经由 `scripts/check-release-ci.sh` 校验：必须匹配 `mygo.json` 的版本，且标签指向的提交必须有通过的 `main` CI。标签流水线重新打包并上传 Windows 安装器、便携版和 `SHA256SUMS`。

Windows 安装器在 Ubuntu 上用 NSIS 交叉制作，同时提供 amd64 和 arm64。构建前会通过 Bun 编译 `frontend/`（React 19 + Vite 6 + Tailwind CSS v4 + TypeScript 5）并以 `-overlay` 嵌入二进制，构建使用 `CGO_ENABLED=0 GOFLAGS="-tags=tulai_fingerprint_bundle" go tool mygo build -platform windows/amd64,windows/arm64`，随后由 `scripts/collect-dist.sh windows` 将 `build/windows-<arch>/tulai-setup-<ver>-<arch>.exe` 与 `tulai.exe` 收集为发布附件。本地 Windows x64 构建可运行 `build-windows.cmd`；macOS 和 Linux 用户可自行运行 `./build.sh` 构建源码或使用历史发布包。

## 发布新版本

在根目录 `mygo.json` 和 `cmd/tulai/version.go` 的 `ProductVersion` 中填入相同版本，并在 `CHANGELOG.md` 添加对应的 `## X.Y.Z` 段落。推送 `main` 后，等该提交的 CI 通过再推送标签。GitHub Release 正文从这一段读取。

```sh
git checkout main
git pull origin main
git tag vX.Y.Z
git push origin vX.Y.Z
```

推送标签后，标签流水线会核对版本和提交、构建附件并发布。完成后在 GitHub Release 页面可以下载该版本。

再跑一次同一个标签的 workflow 会覆盖同名附件，不会另开一个 Release。

## 附件

本版提供以下附件。安装器上传后，GitHub 会将文件名中的空格转换成点。

| 系统 | 文件 | 怎么用 |
|---|---|---|
| Windows 安装器 | `tulai.Setup.0.1.45.amd64.exe`、`tulai.Setup.0.1.45.arm64.exe` | 选择与系统架构相符的文件，安装到当前用户目录。 |
| Windows 便携版 | `tulai-0.1.45-windows-amd64.exe`、`tulai-0.1.45-windows-arm64.exe` | 选择与系统架构相符的文件，直接运行。 |

`SHA256SUMS` 覆盖上表所有附件，格式是 `sha256sum` 的两空格文本行，Windows 安装器使用上传前带空格的原名。Actions artifact 另有 `SHA256SUMS.txt`。

`dpkg` 把程序装到 `/opt/tulai`，并在 `/usr/bin/tulai` 放命令。配置库位置见[使用指南](USAGE.md#本地数据与迁移)。

## 签名限制

- **macOS 历史包**：ad-hoc 签名，没有公证。本机打出来的包可以在那台 Mac 上跑；拷到别的 Mac，Gatekeeper 会拦。右键打开，或 `xattr -dr com.apple.quarantine /Applications/tulai.app`。要去掉这个限制，需要 Apple Developer ID 和公证配置。
- **Windows**：没有证书。SmartScreen 会提示未知发布者。安装器仍然是当前用户安装。
- **Linux 历史包**：deb 没有系统包签名；已有更新压缩包由 MyGo 清单提供验签。

## 从 GitHub 更新

桌面端通过 GitHub Releases 检查正式版。从 0.1.34 起，Windows 安装版和便携版使用 Release 的 `SHA256SUMS` 和 GitHub 附件摘要校验下载。旧 MyGo 安装版需要签名更新清单，升级到 0.1.34 请手动运行本版安装器。

Windows 专版成为最新正式版后，旧 macOS 和 Linux 客户端仍会检查该版本；它们可能提示发现更新或检查失败，但无法安装其中的 Windows 包。可在设置中关闭自动检查，并继续使用历史版本。

检查地址优先通过默认镜像与 GitHub API 并发测速选优（并在 API 限流时自动回退至 `github.com/xxww0098/tulai/releases/latest` 与 `SHA256SUMS`）：

```text
GET https://api.github.com/repos/xxww0098/tulai/releases/latest
```

`User-Agent` 为 `tulai/<当前版本>`。只接受这个 API 和 `github.com` 上 `xxww0098/tulai` 的发布附件；下载时允许 GitHub 跳到它自己的附件域名。草稿和预发布不算。镜像是在这些地址前面加前缀，所以检查和下载的镜像地址也跟着仓库路径走。

入口：

| 入口 | 行为 |
|---|---|
| 启动后，以及大约每 6 小时 | 静默检查。设置里的「启动时自动检查更新」默认开着。发现新版本时只在侧栏底部显示提示，不弹窗。关掉之后不再后台检查。 |
| 侧栏「新版本」 | 「查看」打开更新设置，「忽略」收起提示。 |
| 任务还在跑 | 点击「更新到」后，桌面端等任务结束再安装。 |
| 「设置 → 关于与更新」 | 显示当前版本、检查更新、安装新版和选择更新策略（含下载进度、来源和实时速度）。 |
| `tulai update` | 终端里检查并安装。自动多源测速与并发分段加速。 |
| `tulai update --check` | 只打印当前版本和最新版本。 |
| `tulai version` | 打印桌面端版本。 |

下载采用多源并发测速选优 + 6 路并发 HTTP Range 分段下载与断流/低速自动切换（实现见 [`internal/update/policy.go`](../internal/update/policy.go)、[`internal/update/fetch.go`](../internal/update/fetch.go) 与 [`internal/update/race.go`](../internal/update/race.go)），同时遵循「设置 → 浏览器与网络」中的全局代理或系统代理。镜像前缀保存在配置项 `update_mirror`（CLI 可用 `TULAI_UPDATE_MIRROR` 覆盖）：留空时自动在内置默认镜像（`edgeone.gh-proxy.org`、`cdn.gh-proxy.org`、`gh-proxy.org`、`ghfast.top`、`gh-proxy.com`、`ghproxy.net`）与直连源之间测速选优（配置了代理时直连优先）；填 `off` 时仅直连 GitHub；选择或输入自定义前缀（支持逗号分隔多个）时优先尝试指定镜像并在异常时自动回退其余线路。「设置 → 关于与更新」的「更新下载线路」提供自动测速、多组常用加速节点、仅 GitHub 直连以及自定义镜像前缀输入。

Windows 安装版使用安装器更新，便携版通过退出后的 PowerShell 替换 exe。发布流水线在上传前生成 `SHA256SUMS`。桌面更新器只比较桌面端的 `x.y.z` 版本。扩展 zip 独立编号和更新。

以下是各平台旧更新器选择附件的规则；新发布仅包含 Windows 附件。GitHub 会把上传名里的空格改成点，`SHA256SUMS` 里仍是原来的带空格名字；两边都认。

| 系统 | 怎么判断 | 下载 | 装到哪里 |
|---|---|---|---|
| Linux，普通或 `~/.local` | 不是下面的 deb 或 AppImage | `tulai-<版本>-linux-<架构>.tar.gz` | `~/.local/tulai.app`，并在 `~/.local/bin/tulai` 放命令（与历史用户安装脚本位置一致）。 |
| Linux，AppImage | 正在跑的文件名以 `.AppImage` 结尾 | 先找 `tulai-<版本>-linux-<架构>.AppImage`，没有就用上一行的 tar.gz | 这份发布不附带 AppImage，所以走 tar.gz，装到 `~/.local`。 |
| Linux，deb | 正在跑 `/usr/bin/tulai` 或 `/opt/tulai/` | `tulai_<版本>_<架构>.deb` | 不申请管理员权限。校验后把 `sudo dpkg -i …` 印出来，并打开已下载的包。 |
| Windows，安装器或开发运行 | 路径里有 `\Programs\`、`Program Files` 或 `go-build` | `tulai.Setup.<版本>.<架构>.exe`（收集发布附件时转换为带空格的旧名称） | 退出后打开 NSIS 安装器。 |
| Windows，免安装 exe | 其他路径 | `tulai-<版本>-windows-<架构>.exe` | 退出后用 PowerShell 替换当前 exe 再打开。 |
| macOS，正在跑 `.app` | `….app/Contents/MacOS/tulai` | `tulai.<版本>.dmg`（通用二进制；收集发布附件时转换为带空格的旧名称） | 换掉当前的 `tulai.app`，并去掉隔离属性。 |
| macOS，其他 | 开发运行 | 同一个 dmg | 复制到 `~/Applications/tulai.app`。 |

历史 Linux 包装到 `~/.local` 时，桌面项文件名是 `tulai.desktop`，启动命令是 `tulai`。

旧更新器下载后核对两处摘要，对不上就删除文件、不安装：

1. 附件 API 里的 `digest`（`sha256:…`），有的话必须和 `SHA256SUMS` 同一行一致。
2. 文件本身的 SHA256 必须等于 `SHA256SUMS` 里的记录。`SHA256SUMS` 自己的 `digest` 也会先核对。

没有 `SHA256SUMS` 就拒绝安装。

### 未签名

旧更新器的校验和只能证明文件和这次 Release 相同，不能代替开发者签名。

- **macOS**：ad-hoc 签名，没有公证。旧更新器会执行 `xattr -dr com.apple.quarantine`。别的 Mac 上 Gatekeeper 仍可能拦截，需要在访达里右键打开。
- **Windows**：没有证书。安装器和替换后的 exe 都可能被 SmartScreen 拦住，需要选择仍要运行。
- **Linux**：deb 没有系统包签名。用户目录安装不需要 root；deb 必须自己执行印出来的 `sudo dpkg -i`。

Release 说明里的「检查更新」一段由 `.github/workflows/ci.yml` 写上。从 0.1.1 起安装包里有这个入口。还在用 0.1.0 的人要先手动装这一版。

## 下一次版本

桌面端要升版本时，同时改 `mygo.json` 的 `version` 和 `ProductVersion`，在 `CHANGELOG.md` 记录用户可见的变化。等发布提交通过 `main` CI，再推送 `vX.Y.Z` 标签。
