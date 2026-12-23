# 直播弹幕助手（Live Danmu）

一款清爽、好用的多平台直播弹幕实时查看工具，支持 **斗鱼直播**、**哔哩哔哩**、**虎牙直播**。

## 界面预览

![界面预览](./docs/preview.jpg)

## 功能亮点

- **多平台支持**：一站式查看斗鱼、B站、虎牙直播间的实时弹幕、礼物、观众进场、醒目留言与升级提醒，支持直接输入数字房间号或英文房间别名。
- **自由分栏布局**：可以从顶部把「弹幕、醒目留言、礼物、进场、通知」拖进画面中，自由拆分成 1 到 3 栏，还能随时拖动分隔线调整每栏大小。
- **官方表情与礼物展示**：自动呈现斗鱼、B站官方表情图片，清晰展示礼物名称、数量、连击与主播开播状态。
- **舒适的阅读体验**：支持深色 / 浅色模式切换，可自由调节字号、行间距、卡片透明度与关键词搜索，桌面端与手机平板都能顺畅使用。

## 快速开始

### 方式一：下载单文件程序（推荐）

前往 [Releases](https://github.com/MyFaith/live-danmu/releases/latest) 下载对应系统的压缩包，解压后直接运行即可，无需安装运行环境（macOS / Linux 压缩包已保留可执行权限）：

| 系统 | 下载文件 |
| --- | --- |
| Windows（64 位） | `live-danmu-windows-x64.zip` |
| macOS（Apple 芯片） | `live-danmu-macos-arm64.tar.gz` |
| macOS（Intel 芯片） | `live-danmu-macos-x64.tar.gz` |
| Linux（64 位） | `live-danmu-linux-x64.tar.gz` |
| Linux（ARM64） | `live-danmu-linux-arm64.tar.gz` |

启动后会自动打开浏览器，并在控制台显示本机和局域网访问地址。

- **自定义端口**：`PORT=8090 ./live-danmu-macos-arm64`（或加上 `--port 8090`）
- **不自动打开浏览器**：`AUTO_OPEN=false ./live-danmu-macos-arm64`（或加上 `--no-open`）

**macOS 首次运行提示**

由于未做 Apple 开发者公证，浏览器下载并解压后首次运行仍可能被系统拦截。可在终端执行以下命令后启动（Intel 机器请替换为 `live-danmu-macos-x64`）：

```bash
xattr -d com.apple.quarantine live-danmu-macos-arm64
./live-danmu-macos-arm64
```

### 方式二：Docker 部署

```bash
docker run -d --name live-danmu -p 8080:8080 ghcr.io/myfaith/live-danmu:latest
```

也可以自行构建镜像：

```bash
docker build -t live-danmu .
docker run -d --name live-danmu -p 8080:8080 live-danmu
```

### 方式三：本地开发与自行打包

```bash
# 安装依赖
pnpm install

# 启动本地开发
pnpm dev

# 构建单文件程序（输出到 apps/server/dist/live-danmu-server）
pnpm build
```

## 发布新版本

推送形如 `v2.0.1` 的标签后，GitHub Actions 会自动：

1. 构建并推送多架构 Docker 镜像到 `ghcr.io/myfaith/live-danmu`；
2. 构建 Windows、Linux（x64 / ARM64）、macOS（Intel / Apple 芯片）五个平台的单文件可执行程序并完成自检；
3. 创建 GitHub Release，上传五个可执行文件和 `SHA256SUMS.txt` 校验文件。

```bash
git tag v2.0.1
git push origin v2.0.1
```

Pull Request 只做构建验证，不会发布 Release 或推送镜像；普通分支推送不会重复触发构建。需要时也可在 Actions 页面手动触发。
