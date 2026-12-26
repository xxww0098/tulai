# 受管 Chromium 159 与账号指纹

图来只使用受管 Chromium，首装基线为 159。[仓库内的指纹模块](../fingerprint/README.md)负责下载、校验、安装、进程管理、账号设备配置和私有驱动。Chromium 二进制来自 [Moltskin 的独立内核发行包](https://github.com/yushui2022/Moltskin-Browser/releases/tag/chromium-kernels)。运行时无需启动 Moltskin 桌面程序、Python 服务或系统浏览器。

## 安装与更新

在首次配置向导中点击「下载 Chromium」，或前往「设置 → 浏览器与网络」点击「下载安装 Chromium 159」。首次安装使用 [release.go](../fingerprint/kernel/release.go) 中固定的文件名和 SHA-256。

| 目标平台 | Chromium | 构建修订 | 归档 | 受管可执行文件 |
|---|---|---|---|---|
| macOS Apple Silicon | 159.0.8154.113 | v118 | tar.gz | `Moltskin Browser.app/Contents/MacOS/Chromium` |
| Windows x64 | 159.0.8154.113 | v118 | zip | `chrome.exe` |
| Linux x64 | 159.0.8154.59 | 无独立修订号 | tar.gz | `chrome` |

macOS 和 Windows 的首装包对应上游[推荐内核目录](https://github.com/yushui2022/Moltskin-Browser/blob/main/chromium/kernels_catalog.json)。Linux 使用固定发行标签单独提供的 x64 包。macOS Intel、Windows ARM64 和 Linux ARM64 没有对应的受管包。Windows ARM64 设备可在支持 x64 仿真的系统上使用 x64 版图来。Linux 需使用普通用户并允许 Chromium 创建沙箱。若容器限制用户命名空间，安装自检可能会中止，候选版本不会启用。

- **运行环境**保存在应用数据目录的 `runtime/chromium/`。图来只使用这里启用的受管运行环境。不同账号可以在同一份已验证内核清单内选择版本。Windows x64 发布构建通过 `tulai_fingerprint_bundle` 嵌入 Node `v24.22.2` 和 `playwright-core 1.62.0`。其他构建按平台下载 Node 并检查 SHA-256，再按 [package-lock.json](../fingerprint/kernel/driver/package-lock.json) 安装驱动。所有平台均单独取得 Chromium。
- **在线更新**只读取上游 `chromium-kernels` 标签。上游将这个长期存放独立内核的标签标记为预发布。图来排除草稿，按平台、架构、归档格式、大小、SHA-256 和四段版本号筛选，版本相同时按数字比较修订号。桌面端保存选中的完整发行记录，前端只接收版本和预览 ID。自动更新与手动安装共用校验流程。
- **安装自检**先校验归档，再解压到新的 `kernels/versions/release-*` 目录。模块先核对内核报告的版本和必需能力，再用独立临时资料打开本地测试页，检查主版本、CPU 核数、内存、屏幕大小、缩放、语言、时区、深色模式、Canvas 读回和文字测量。每次启动还会通过私有管道核对 Chromium 的四段版本号和初始页面，版本不符会关闭进程。通过后才原子更新 `kernels/active.json`。首次安装还需发布 `.active` 运行目录标记。取消或失败会清理候选目录，原有进程可以继续使用已经打开的内核。
- **并发安装**通过文件锁串行化。取得锁后重新检查启用版本，过期的更新预览无法降级已安装的内核。
- **下载线路**支持直连、代理和 GitHub 镜像。镜像只提供文件，校验值来自仓库内的首装清单或发行记录。设置 `TULAI_FINGERPRINT_MIRROR=off` 可关闭镜像，也可传入用逗号分隔的镜像前缀。
- **本地归档**可在首次安装前通过 `TULAI_FINGERPRINT_ARCHIVE` 指向当前平台的固定内核文件。文件必须与首装 SHA-256 一致。此选项只替代浏览器归档下载，未内置的 Node 与 Playwright 仍需单独准备。

## 配置一个账号

在「浏览器」页打开账号菜单，选择「指纹设置」。保存只更新该账号的偏好。已打开的窗口会沿用启动时的配置，关闭后再启动才能看到修改。

| 页签 | 可设置或检查的内容 |
|---|---|
| 基本 | 语言标签、IANA 时区、窗口宽高、网页外观。窗口尺寸成对填写，留空使用预设。 |
| 设备与内核 | 选择本机系统或 Windows、macOS、Linux、Android、iOS 预设。系统版本和架构决定可选的处理器、内存、屏幕、缩放和显卡组合。WebGL 与 WebGPU 共用一组显卡信息。 |
| 隐私 | 分别选择 Canvas、AudioContext 与 ClientRects 的策略，管理 WebGL 调试信息、本地字体、语音列表、摄像头和麦克风、定位。 |
| 网络 | 设置 WebRTC 策略，按需检查出口、填入建议的语言和时区，或明确开启每次启动时匹配地区。 |
| 实测 | 读取上一次本地检测，或新建一次检测。可筛选差异和不可用项目。 |
| 模板 | 选择内置模板、保存或删除本机模板、导入或导出 JSON。 |

「本机系统」保留 Chromium 的系统标识。在 Apple 芯片的 Mac 上，图来会按本机 macOS 版本筛选显卡。如果无法获得系统版本，则保留本机显卡。显卡与逻辑处理器需匹配，例如 [Apple 的 M5 Pro 规格](https://support.apple.com/en-gb/126318)支持 15 核和 18 核两档。

选择「本机系统」并保留自动屏幕时，有窗口模式记录这个账号的显示器工作区、缩放、色深和色域。后台任务优先复用本账号的有效记录。首次运行或记录无效时使用设备预设。选择其他系统或指定屏幕后，固定屏幕和缩放，不再套用本机显示记录。触控模拟使用手机视口、触控事件与移动端标识，仍运行桌面 Chromium。页面布局可能变化，依赖桌面控件的任务建议使用桌面预设。iOS 模拟不提供 Safari 或原生系统服务。

**内核版本**默认跟随图来更新。可固定同一运行环境里已通过安装自检、仍在受管目录中的版本。「设备与内核」可展开当前版本报告的能力。灰色选项表示内核未提供相应能力。例如 Linux 首装版本没有「仅系统预装语音」。固定版本缺失、显式设置不受支持，或资料已被更高 Chromium 主版本使用时，保存或启动会提示调整。可改为跟随更新，或先安装可用的更高版本。不要删除资料里的 `Last Version`。

### 隐私与网络

- Canvas、音频和文字布局测量默认在内核支持时使用各自稳定的扰动。可分别恢复原始值。禁止 Canvas 读回可能导致网页图片编辑、下载或导出失败。WebGL 调试信息可单独阻止。WebGPU 是否能取得适配器还取决于运行环境。
- 本地字体可限制读取与枚举。语音可按内核能力仅保留预装项。Windows 预设还可使用网页语言，需要填写语言。摄像头与麦克风共用一项访问策略。自定义定位要求纬度、经度与精度，只保存在本机账号配置中，网站仍需获得定位授权。
- 账号代理优先于全局代理和代理环境变量。HTTP 支持认证，SOCKS5 使用无认证代理。使用代理时总是禁止非代理 WebRTC UDP 流量。手动限制可能影响网页通话。
- 「检测出口」通过当前配置向 [IP.SB](https://ip.sb/api/) 的 `https://api.ip.sb/geoip` 发起一次 HTTPS 请求。服务会看到出口 IP。请求不携带账号名、网站 Cookie、设备种子或自定义坐标。检测无代理时直连，代理失败不回退到直连，不跟随重定向。展示的延时是本次查询耗时，地区推断的语言仅供参考。结果只在当前设置窗口展示。「填入语言和时区」生成可编辑草稿，保存后生效。
- 「每次启动时按出口匹配语言和时区」默认关闭。开启时，每次新启动该账号才会发起上述查询并对本次进程应用地区建议。查询失败或地区信息不完整会阻止启动。关闭此开关即可使用手动值。查看设置、读取报告、临时复现实测均不会触发查询。

### 查看实测结果

运行中的账号使用同一 Chromium 进程内新建的离线上下文。检测页完全由本机响应，检查结束即关闭。它不读取服务商页面、登录态或网站历史授权，不调用摄像头、麦克风或实际定位。关闭状态下，图来以临时资料和已保存设备在后台复现，不复制 Cookie 或登录目录。若开启了启动时匹配出口，离线复现使用手动语言和时区，实际匹配结果请在账号运行时检查。

「一致」与「有差异」比较可明确预期的值，包括浏览器主版本、屏幕、WebGL 厂商和渲染器。离线请求头和 Worker 以页面读数作对照。「仅观测」表示没有固定对照值，例如画布、音频和布局的本地摘要。相同摘要不代表所有策略都已生效。「不可用」表示本次没有读到相应数据，例如无图形适配器的环境或缺少客户端提示的页面。字体权限状态无法完整反映内核的字体过滤。设置或选用的版本变化后，旧报告会标记过期。报告用于本地配置核对，不评估第三方网站的判定结果。

### 模板与批量应用

「模板」提供自动分配、限制访问、三种桌面系统和两种触控模拟，也可保存最多 50 个本机模板。导入只产生草稿。导出格式为 `tulai.chromium.preferences.v1`，只包含设置，不包含身份、代理、Cookie 或实测报告。保存模板或导出时，自定义定位改为阻止，启动时匹配出口的授权被移除。带有坐标、联网授权或未知字段的文件无法导入。

勾选多个账号，点击工具栏「指纹设置」，先套用模板或编辑草稿。确认页会列出所有目标，包括被筛选隐藏的已选账号。确认后以整份草稿替换所选账号的偏好，保留各自的身份、登录资料和代理。写入前统一检查所有目标。写入中断时尝试还原先前的改动，若还原失败会提示核对。

## 账号与资料

| 应用数据目录下的位置 | 内容 |
|---|---|
| `BrowserData/Fingerprint/<账号目录>/.tulai-profile.json` | 账号的 `identity` 与 `preferences`。查看或预先保存偏好不会分配新身份。首次启动或主动实测时分配持久化种子和设备。 |
| `BrowserData/Fingerprint/<账号目录>/.tulai-host-display.json` | 仅本账号使用的显示器缓存。 |
| `BrowserData/Fingerprint/<账号目录>/.tulai-device-report.json` | 最近一次本地实测和配置校验摘要，不存储出口 IP、代理密钥或定位坐标。 |
| `BrowserData/.tulai-device-templates.json` | 本机自定义模板。 |
| `runtime/chromium/runtime-*/kernels/active.json` | 当前启用版本及仍可供账号固定的已验证版本记录。 |

图来只读取当前格式。旧内核安装目录与旧格式配置不会被导入。已有 Chromium 登录资料保留，网站可能要求重新登录。每个账号使用独立进程锁，账号改名时仍使用原目录。删除前会检查路径边界、符号链接和占用情况。

## 模块分工

| 位置 | 职责 |
|---|---|
| [fingerprint/kernel](../fingerprint/kernel) | 发行包选择、安装和更新、版本能力、进程与资料锁、私有 Node 驱动、账号报告 |
| [fingerprint/profile](../fingerprint/profile) | 生成和验证设备组合，管理账号偏好、批量写入、模板和导入导出 |
| [fingerprint/network](../fingerprint/network) | 用户授权的出口查询、代理检查和地区建议 |
| [internal/fingerprint](../internal/fingerprint) | 图来本地的 `fingerprint://` 句柄注册和类型化页面操作 |
| [internal/browser](../internal/browser) | 账号到进程的映射、启停串行化、代理配置和窗口退出通知 |
| [internal/cdp](../internal/cdp) | 页面会话、输入、截图、导航和事件 |

Go 与受管 Node 驱动通过标准输入输出通信。驱动通过 Playwright 私有 CDP 管道控制专用 Chromium。`fingerprint://` 只用于进程内查找，不开放 TCP 端口。页面桥在隔离世界运行。测试和生产都不连接系统浏览器、外部调试端口或用户另行打开的浏览器。

## 验证

在仓库根目录执行。根模块的 `./...` 不会进入独立子模块。

```sh
go -C fingerprint vet ./...
go -C fingerprint test -short -race ./...
npm ci --prefix fingerprint/kernel/driver --ignore-scripts --omit=dev --no-audit --no-fund
node --test fingerprint/kernel/driver/*.test.mjs
go test -short -race ./...
```

使用独立测试目录执行真实内核验证。测试使用临时资料和本地页面，不登录真实服务商，不发送真实生成任务。

```sh
export TULAI_FINGERPRINT_TEST_DATA="$(mktemp -d)"
go run ./cmd/tulai-fingerprint-smoke
go test -count=1 -timeout 30m -p 1 github.com/xxww0098/tulai/fingerprint/... ./internal/fingerprint ./internal/browser ./internal/cdp ./internal/captcha ./internal/strategy
go test -count=1 -run 'TestManagedFingerprintSubmitsTenPerMessageAndMapsReversedResults|TestBatchClosesRealHeadlessBrowsers' ./internal/tasks
go test -count=1 -run TestQwenIntlLoginWindowClosesAfterOAuthReturn ./internal/ui
```

macOS 的持久账号使用系统钥匙串。临时目录内的测试资料保留 Playwright 的 `--use-mock-keychain` 参数。`TestManagedFingerprintAppliesEditedPreferences` 检查实际启动参数。自检与测试只使用临时资料，不修改系统钥匙串。
