<a name="readme-top"></a>

<div align="center">

<img src="docs/pictures/banner.png" alt="LitePan" width="100%">

# LitePan

一个面向个人与家庭媒体库的网盘聚合管理工具。

[![License][license-shield]][license-url]

</div>

> [!NOTE]
> 本项目 fork 自 [Ponphil/LitePan](https://github.com/Ponphil/LitePan)，在原项目基础上持续维护和整理。

## 项目简介

LitePan 使用 Go 编写，提供统一的网盘文件管理、媒体整理、STRM 生成、离线下载和网盘资源搜索能力。项目包含 Vue/TypeScript Web 界面，可通过 Docker Compose 快速部署。

## 主要功能

<table>
  <tr>
    <td width="50%" valign="top" align="center">
      <h3>网盘聚合管理</h3>
      <p align="left">统一管理多个网盘账号，在一个界面中浏览和操作文件。</p>
      <img src="docs/pictures/feature-browser.png" alt="网盘聚合管理" height="220">
    </td>
    <td width="50%" valign="top" align="center">
      <h3>跨盘传输</h3>
      <p align="left">优先使用秒传能力，不满足条件时自动上传。</p>
      <img src="docs/pictures/feature-crosstransfer.png" alt="跨盘传输" height="220">
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top" align="center">
      <h3>STRM 媒体库</h3>
      <p align="left">生成 <code>.strm</code> 文件，对接 Emby、Jellyfin 等媒体服务器。</p>
      <img src="docs/pictures/feature-strm.png" alt="STRM 媒体库" height="220">
    </td>
    <td width="50%" valign="top" align="center">
      <h3>STRM 刮削</h3>
      <p align="left">生成 nfo 和海报信息，方便维护媒体库。</p>
      <img src="docs/pictures/feature-strm-scrape.png" alt="STRM 刮削" height="220">
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top" align="center">
      <h3>媒体整理</h3>
      <p align="left">基于 TMDB 识别媒体信息，预览后整理文件和目录。</p>
      <img src="docs/pictures/feature-organize.png" alt="媒体整理" height="220">
    </td>
    <td width="50%" valign="top" align="center">
      <h3>自动联动</h3>
      <p align="left">串联整理、STRM、刮削和媒体库刷新流程。</p>
      <img src="docs/pictures/feature-automation.png" alt="自动联动" height="220">
    </td>
  </tr>
</table>

此外还支持：

- WebDAV 和 FUSE 本地挂载；
- 302 直链、缓存保持、命名对齐；
- HTTP、磁力链接和电驴链接离线下载；
- 115、夸克等网盘的分享链接转存；
- 基于 PanSou 的跨网盘资源搜索与一键转存。

## 离线下载与分享转存

“离线下载”同时支持链接任务、BT 种子和分享转存。分享转存直接调用目标网盘接口，不经过本地下载和重新上传。

| 网盘 | 普通离线下载 | 分享链接转存 | 认证要求 |
| --- | --- | --- | --- |
| 115 Open | HTTP / HTTPS / FTP / Magnet / ED2K / BT | `115.com`、`anxia.com`、`115cdn.com` | Open OAuth；分享转存还需要网页版 Cookie |
| 夸克网盘 | HTTP / HTTPS / Magnet | `pan.quark.cn` | 账号 Cookie |
| 123 云盘 Open | HTTP / HTTPS | 暂未支持 | Open API 凭据 |
| 光鸭云盘 | HTTP / HTTPS / FTP / Thunder / Magnet | 暂未支持 | 账号凭据 |
| 其他支持上传的网盘 | HTTP / HTTPS / Magnet | 暂未支持 | 对应账号凭据 |

分享链接只能转存到相同网盘类型的账号。例如，夸克分享链接需要选择已配置的夸克账号作为目标账号。

### 分享转存流程

1. 在文件浏览器中选择目标网盘账号和保存目录。
2. 打开“离线下载”，切换到“分享转存”。
3. 粘贴分享链接或完整分享文案，并按需填写提取码。
4. 解析分享链接，选择需要转存的文件或文件夹。
5. 确认保存位置后提交转存任务。

115 分享转存需要在对应的 115 Open 账号中配置当前账号的网页版 Cookie。Cookie 属于敏感凭据，请只保存在自己的 LitePan 实例中，并在 Cookie 失效后及时更新。

除手动提交外，PanSou 搜索结果和后台“影视搜索转存”测试列表也支持一键转存。分享链接走对应网盘的转存接口，磁力和电驴链接则交给支持离线下载的账号处理。

## PanSou 资源搜索

PanSou 资源搜索可以按片名聚合多个网盘平台的分享资源，并将搜索结果直接转存到已配置的网盘账号。

### 配置

1. 进入“设置 → PanSou 资源搜索”，启用功能。
2. 配置 PanSou 服务地址，默认地址为 `https://so.252035.xyz`。
3. 根据服务端要求填写 Basic Auth 或 API Token。
4. 选择需要搜索的平台，并在后台“增强工具 → 影视搜索转存”中测试连接。

PanSou 是第三方聚合服务，服务可用性和返回内容取决于上游。密码和 Token 等凭据应当仅保存在自己的实例中。

## 快速开始

除手动粘贴外，前台 PanSou 搜索结果与后台「影视搜索转存」测试列表均提供「转存」按钮：选择目录后，分享链接会整份转存，磁力 / 电驴链接则交给支持离线下载的账号执行。

分享转存完成后会进入现有离线任务记录，并触发目录缓存失效、文件列表刷新和“离线下载完成”自动联动。空选择、过期 preparation、账号不匹配和重复提交都会返回校验错误。

---

## ▎ 资源搜索（PanSou）

基于 PanSou 系列 API 的网盘资源聚合搜索：一次输入片名，即可跨多个已配置网盘平台检索分享链接，找到后可在结果右侧一键转存到自己的网盘目录，也可复制到离线下载 / 分享转存中手动提交。

### 开启与配置

1. 进入后台「设置 → PanSou 资源搜索」，启用功能。
2. 配置 PanSou 服务地址（默认 `https://so.252035.xyz`）。若上游需要鉴权，可填写 Basic Auth 用户名 / 密码，或 API Token。
3. 按需配置搜索平台范围（115、夸克、百度、阿里云盘、迅雷、天翼、UC、PikPak、磁力、ED2K 等）。仅 PanSou 认可的平台代号会被保留，避免“有配置却搜不到”。
4. 可在后台「增强工具 → 影视搜索转存」中直接测试关键词与平台组合。

### 使用方式

- 启用后，前台首页显示资源搜索入口；文件浏览器中也可随时打开 PanSou 搜索面板（需要管理员身份登录）。
- 输入片名搜索，结果按网盘平台展示分享链接与提取码。
- **一键转存**：每条结果右侧都有「转存」按钮，点击后在弹窗中选择目标网盘账号与保存目录（可新建文件夹），确认后整份资源直接转存到自己的网盘：
  - 分享链接（夸克 / 115 等）走对应网盘的分享转存接口，不经过本地下载与重新上传；
  - 磁力、电驴等链接会自动切换到支持离线下载的账号执行；
  - 站点没有可接收该资源的账号时按钮会置灰并说明原因（跨平台分享链接需要先绑定对应平台的网盘账号）。
- 后台「增强工具 → 影视搜索转存」的连通性测试结果同样提供「转存」入口，可先行验证一键转存链路。
- 复制目标链接后，也可在对应网盘账号的「离线下载 → 分享转存」中手动提交；两种方式共用同一套转存任务与进度追踪。

> [!NOTE]
> PanSou 为第三方聚合服务，可用性与返回内容取决于其上游服务。密码 / Token 属于敏感凭据，请仅保存在自己的 LitePan 实例中。

---

## AI 媒体助手（管理员）

1. 在 **辅助工具 → 增强工具** 配置 PanSou 和默认 AI 模型，启用 AI 辅助增强；先测试网盘账号、目录整理、STRM 和 TMDB 刮削任务可单独运行。
2. 不需创建自动联动规则。为网盘配置整理源目录和同账号的递归 STRM 任务。库类型取自整理任务的 `movie/tv` 类型和 STRM 任务路径、名称、分组或输出目录里的「电影 / 剧集」等明确标签；无法判定或配置冲突的任务不会入选。本地 STRM 分组只用于判断类型和输出，不当作网盘路径。
3. 输入「搜索某部影片」只搜索不写入；输入「把 2023 年剧版《三体》入库到剧集库」，助手会查 PanSou 和 TMDB，在真实候选中推荐作品、资源和目标库。可在确认前改选。确认卡显示正式片名、年份、类型、TMDB ID、网盘目录和本地 STRM 分组。仅在服务端按对应 `movie` 或 `tv` 端点核实 ID 后才可提交。
4. 确认后在整理源目录下新建本次专属的 `LitePan-<UUID>` 子目录进行转存。仅扫描该子目录的媒体文件，AI 逐文件核对来源；剧名或集编号不规范时参考相对路径、父目录、资源标题和已确认的 TMDB 作品。不能从实际文件获取证据、季集越界、重复或同一电影含多个媒体文件，均停止。通过后才用整理执行器移动和规范命名，不覆盖已有文件。字幕等非媒体文件与暂存目录不会自动删除。
5. 仅为整理回执中的文件生成 STRM，不执行全库同步或删除。刮削核对 STRM 引用的账号和文件 ID，按锁定的 TMDB 类型和 ID 获取详情，检查已有 NFO；写入后读回作品类型与 ID。开启分集元数据时也会核对季集与 TMDB 分集 ID。冲突时不覆盖已有 NFO，后续步骤停止。聊天页的「最近入库记录」可查看执行结果。

**范围与隐私：**对话、候选标题、目标摘要以及本次媒体文件的相对路径、剧集编号会发送给配置的模型服务，不会发送驱动凭据或确认令牌。失败不会回滚已完成的转存或移动，服务重启也不会重放写操作；请先核对记录和暂存目录再决定是否重试。

## 快速开始

### Docker Compose

```yaml
services:
  litepan:
    image: ghcr.io/q107580018/litepan:latest
    container_name: litepan
    restart: unless-stopped
    ports:
      - "5211:5211"
      # 内置 Magnet 的 TCP/uTP/DHT 监听端口；若在后台修改，需同步调整映射
      - "42069:42069/tcp"
      - "42069:42069/udp"
    environment:
      - TZ=Asia/Shanghai
    volumes:
      - ./data:/app/data
      - ./strm:/app/strm
      - ./mounts:/app/mounts:shared
      # 可选：将 FUSE 读缓存单独映射到更快的磁盘
      # - ./fuse_read_cache:/app/data/fuse_read_cache
    devices:
      - /dev/fuse:/dev/fuse
    pid: "host"
    privileged: true
```

启动服务：

```bash
docker compose up -d
```

然后访问 `http://你的IP:5211`。首次登录后请立即修改管理员密码。使用 FUSE 挂载时，宿主机需要提供 `/dev/fuse`，并保留示例中的相关权限配置。

镜像发布到 GitHub Container Registry：

```bash
docker pull ghcr.io/q107580018/litepan:latest
```

如需固定当前版本，可将 Compose 中的镜像改为 `ghcr.io/q107580018/litepan:v0.6.6`。推送到 `main` 或创建版本标签后，GitHub Actions 会构建并发布 amd64/arm64 镜像。

### 从源码运行

环境要求：Go 1.26.6、Node.js 和 npm。

```bash
# 构建前端依赖并生成 Web 资源
cd web
npm ci
npm run build
cd ..

# Go 测试和构建
make test
make build
```

常用命令：

```bash
make build-nofuse  # 不包含 FUSE 支持的构建
make lint          # Go 代码检查
make docker-build  # 构建本地 Docker 镜像
```

运行时默认使用以下目录和端口：

- HTTP：`5211`
- 数据目录：`./data`
- STRM 目录：`./strm`
- 挂载目录：`./mounts`

可使用以下参数或环境变量覆盖默认配置：

- 参数：`--listen`、`--data-dir`、`--strm-dir`
- 环境变量：`LITEPAN_LISTEN`、`LITEPAN_DATA_DIR`、`LITEPAN_STRM_DIR`、`LITEPAN_DB_PATH`、`LITEPAN_LOG_LEVEL`

## 贡献与反馈

欢迎通过本仓库的 Issue 反馈问题、提出建议或提交改进。提交代码前请先阅读 [AGENTS.md](./AGENTS.md) 了解目录结构、开发命令和代码规范。

外部贡献记录见 [ACKNOWLEDGEMENTS.md](./ACKNOWLEDGEMENTS.md)。

## 许可

本项目使用 [PolyForm Noncommercial 1.0.0](./LICENSE) 许可证，仅允许非商业用途。请同时遵守各网盘服务条款、第三方服务条款和当地法律法规。

第三方依赖及其许可信息见 [THIRD_PARTY_NOTICES.md](./THIRD_PARTY_NOTICES.md)。


[license-shield]: https://img.shields.io/badge/License-PolyForm%20NC-red?style=flat-square
[license-url]: ./LICENSE
