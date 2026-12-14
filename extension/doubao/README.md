# 豆包页面动作

这个目录不是一份单独的扩展，没有 `manifest.json`。加载未打包扩展时指向仓库里的 [`extension/`](../README.md)。那一份扩展会在豆包页面注入本目录的 `page.js`。

页面锚点与桌面端页面脚本保持一致，不依赖易变的临时 class：

- 首页 `https://www.doubao.com/chat/`，主机 `doubao.com`（含 `www` 和裸域）
- 洗图和生图都先确认已进入生图模式，才上传或填词。豆包的工具栏入口（`skill_bar_button_3`）、更多技能菜单和输入区已选标签可能显示「图像生成」或「图片生成」。优先检查可见的 `skill_input_exit_button`，按完整技能名确认，已选中时不重复点击。首次加载时最多等待 12 秒，未能确认则停止任务。在运行日志里搜索 `已选技能` 可核对匹配到的名称。
- 图像模式激活后输入区有「比例」触发按钮（文本「自动比例」/「比例 自动」/「比例 4:3」/「4:3」，`aria-haspopup`），浮层兼容 Radix `[role="menu"]` 下拉与 2026-11 新版 2×4 卡片 Popover（`role="dialog"` / `[data-slot="popover-content"]` / 卡片 `div`），选项 自动 / 9:16 / 2:3 / 3:4 / 1:1 / 4:3 / 3:2 / 16:9。`setOutputRatio` 按「点开浮层→点选项→等触发按钮标签变成目标比例」确认；选中与否以按钮标签为准
- 上传入口 `button[data-testid="upload_file_button"]`，二级菜单全文「上传文件或图片」
- 仍优先写输入区旁边的隐藏 `input[type=file]`，不点击菜单项本身
- 结果必须在 `[data-testid="mdbox_image"]` 内；`message_image_content` 是用户图。空 SVG / blob 占位不算结果
- 批量洗图复用对话时，发送提示词会列出本批附件的唯一文件名。结果仍须通过源图 URI 关联校验；引用旧批次的结果进入「待核对」，不会按当前源文件名保存
- 发送按钮与千问相同：`chat_input_send_button` 或「发送」
- 验证码只检测。客户端推广「立即下载电脑版」旁的「关闭」只在清理附件时点一次

本地核对锚点：

```sh
node extension/doubao/page_test.js
```
