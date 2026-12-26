# 图来指纹浏览器

这个目录是可单独构建的 Go 模块 `github.com/xxww0098/tulai/fingerprint`。图来通过根目录 `go.mod` 的本地 `replace` 使用仓库内的源码。Go 侧只依赖标准库、`golang.org/x/sys` 和 `golang.org/x/text`，无需图来的桌面宿主、数据库、其他浏览器管理程序或相邻仓库。

- [kernel](kernel) 管理 Chromium 159 发行包、驱动安装、版本检查、启动自检和进程生命周期。运行环境只从数据目录下的 `runtime/chromium/` 加载。Go 嵌入私有 [Node 驱动](kernel/driver)，Chromium 可执行文件单独下载。
- [profile](profile) 管理账号设备配置和可编辑偏好。`Read` 只读取，`Preferences.Save` 只更改偏好，`Ensure` 在首次启动或主动实测时生成并保存设备配置。读取时会核对平台支持的硬件组合和屏幕参数。驱动把有窗口运行时的显示记录留在各自账号目录，无窗口运行时按账号读取。
- [network](network) 为显式授权的出口查询提供 HTTPS 客户端。代理由调用方选择，失败时不自动改用直连。
- [internal/state](internal/state) 提供小文件原子替换、限长读取和跨进程锁。

## 在 Go 项目中使用

将本目录放在调用方的 `./fingerprint` 下，保留子模块的 `go.mod` 和 `go.sum`。若从空目录开始，先执行 `go mod init example.com/smoke`。在调用方模块根目录执行以下命令。

```sh
go mod edit -require=github.com/xxww0098/tulai/fingerprint@v0.0.0
go mod edit -replace=github.com/xxww0098/tulai/fingerprint=./fingerprint
```

下面的例子从第一个参数指定的目录获取运行环境。它只使用临时资料和空白页面，退出时关闭浏览器并清理资料。

```go
package main

import (
    "context"
    "fmt"
    "os"
    "path/filepath"
    "time"

    "github.com/xxww0098/tulai/fingerprint/kernel"
    "github.com/xxww0098/tulai/fingerprint/profile"
)

func main() {
    if len(os.Args) != 2 {
        panic("请传入运行环境数据目录")
    }
    ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
    defer cancel()
    data := os.Args[1]
    if _, err := kernel.Ensure(ctx, data, "", nil); err != nil {
        panic(err)
    }
    root, err := os.MkdirTemp("", "tulai-browser-example-*")
    if err != nil {
        panic(err)
    }
    defer os.RemoveAll(root)
    dir := filepath.Join(root, "account")
    prefs := profile.Preferences{Lang: "zh-CN", Timezone: "Asia/Shanghai"}
    if err := prefs.Save(ctx, dir); err != nil {
        panic(err)
    }
    p, err := kernel.Start(ctx, data, kernel.Options{
        Profile: dir, Headless: true, DirectNetwork: true,
    }, os.Stderr)
    if err != nil {
        panic(err)
    }
    defer p.Close()
    var lang string
    if err := p.Evaluate(ctx, "navigator.language", &lang); err != nil {
        panic(err)
    }
    fmt.Println(p.ChromiumVersion, lang)
}
```

将示例保存到调用方的 `main.go` 后执行 `go mod tidy`，再运行 `go run . ./browser-data`。首次运行会下载并校验适合当前平台的运行环境。再次运行会复用已安装的内核，每次都使用新的临时账号资料。

`kernel.Start` 只启动受管清单中的 Chromium，并核对进程报告的完整版本及初始页面。`Profile` 须指向一个专用目录。长期使用时给每个账号分配固定的目录，在下次启动时复用。`CollisionRoots` 可指定要一并检查的账号集合目录，传入当前资料目录本身表示该目录是独立账号。`Proxy` 和 `DirectNetwork` 互斥。

`Process.Evaluate` 在初始页面执行表达式并解码 JSON。`Process.Call` 和 `Process.Subscribe` 提供私有驱动的命令与事件。启动阶段使用传入的 `context.Context`，返回后的进程由调用方通过 `Close` 关闭，可监听 `Process.Context().Done()` 获知退出。

`kernel.Version()` 返回当前平台首次安装的固定版本。`kernel.Installed` 返回实际启用的 `Runtime`。`Runtime.AvailableUpdate(ctx, client)` 返回最新可用的 `*Release`，无更新时返回 `nil`。保留这份对象，调用 `Runtime.Update(ctx, proxy, *release, progress)` 安装预览时选中的文件。可传 `nil` 使用默认 HTTP 客户端，归档下载使用单独传入的代理。

## 设备配置、版本与实测

- `profile.Catalog()` 提供按系统、版本、架构分组的可选硬件、显卡和显示规格。`Profile.Device()` 从账号基础身份和偏好计算本次设备。`Preferences.Validate()` 校验组合与权限策略，拒绝任意启动参数。
- `kernel.Editions(ctx, data)` 返回已登记的可用版本与原生能力。填写 `Preferences.KernelVersion` 可固定版本，留空跟随启用版本。先用 `kernel.ValidatePreferences(ctx, data, prefs, dirs...)` 核对能力和所有资料的版本，再调用 `prefs.Apply(ctx, dirs)` 批量写入已有的专用目录。首次为单个账号创建目录可用 `prefs.Save(ctx, dir)`。
- `profile.Templates(root)`、`SaveTemplate` 和 `DeleteTemplate` 管理本机模板。`Preferences.Export()` 与 `profile.Import(path)` 只传递偏好，去掉自动联网授权并将自定义定位改为阻止。导入不写账号。
- `kernel.Inspect(ctx, data, dir, roots)` 在当前进程的临时离线上下文或独立临时进程中检测设备。`kernel.LastReport(data, dir, saved)` 读取账号的最近一次报告，`Stale` 标出过期结果。检测不会触发出口查询。
- `network.Check(ctx, proxy)` 会访问 [IP.SB](https://ip.sb/api/)。请先取得用户授权。默认启动不会查询出口。显式保存 `Preferences.FollowExit` 后，正常启动会按出口选择语言和时区，查询失败会中止启动。

## 在本目录验证

```sh
go vet ./...
go test -short -race ./...
npm ci --prefix kernel/driver --ignore-scripts --omit=dev --no-audit --no-fund
node --test kernel/driver/*.test.mjs
```

`TULAI_FINGERPRINT_TEST_DATA` 指向已有的测试运行环境时，`go test -count=1 ./kernel` 还会验证实际启动和资料隔离。平台、离线安装、升级规则和应用集成测试见[受管浏览器说明](../docs/FINGERPRINT.md)。
