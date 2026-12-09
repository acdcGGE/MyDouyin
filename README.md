<div align="center">

<p>
  <img src="docs/douyin-icon.png" width="68" height="68" alt="MyDouyin 抖音原生桌面客户端图标">
  &nbsp;&nbsp;
  <img src="docs/hongguo-icon.png" width="68" height="68" alt="MyHongguo 红果短剧桌面模式图标">
  &nbsp;&nbsp;
  <img src="docs/tiktok-icon.png" width="68" height="68" alt="MyTikTok 桌面模式图标">
  &nbsp;&nbsp;
  <img src="docs/bilibili-icon.png" width="68" height="68" alt="MyBili 哔哩哔哩桌面模式图标">
  &nbsp;&nbsp;
  <img src="docs/youtube-icon.png" width="68" height="68" alt="MyYouTube 桌面模式图标">
  &nbsp;&nbsp;
  <img src="docs/renren-icon.png" width="68" height="68" alt="MyRenren 人人视频桌面模式图标">
  &nbsp;&nbsp;
  <img src="docs/tvbox-icon.png" width="68" height="68" alt="MyTV 影视（TVBox）桌面模式图标">
  &nbsp;&nbsp;
  <img src="docs/fanqie-icon.png" width="68" height="68" alt="MyFanqie 番茄小说桌面模式图标">
  &nbsp;&nbsp;
  <img src="docs/live-icon.png" width="68" height="68" alt="MyLive 四平台聚合直播桌面模式图标">
  &nbsp;&nbsp;
  <img src="docs/ximalaya-icon.png" width="68" height="68" alt="MyXimalaya 喜马拉雅有声书与播客桌面模式图标">
</p>

# MyDouyin · MyHongguo · MyTikTok · MyBili · MyYouTube · MyRenren · MyTV · MyFanqie · MyLive · MyXimalaya

**开源原生十合一视频、直播、小说与有声书桌面客户端（macOS / Windows）**

**MyDouyin** 是基于 Go 与 [MyGo](https://github.com/egoist/mygo) 构建的轻量原生桌面软件，在一个窗口内集成 **抖音（MyDouyin）**、**红果短剧（MyHongguo）**、**TikTok（MyTikTok）**、**哔哩哔哩（MyBili）**、**YouTube（MyYouTube）**、**人人视频（MyRenren）**、**TVBox 影视（MyTV）**、**番茄小说（MyFanqie）**、**聚合直播（MyLive）** 与 **喜马拉雅（MyXimalaya）** 十种模式，原生支持 **macOS 13 Ventura 及以上（Apple Silicon / Intel）** 与 **Windows 10/11（x64 / ARM64）**。无需 Electron、无需安卓模拟器、无需额外安装 FFmpeg、Node/Deno 或 yt-dlp，打开即可通过系统硬件解码观看主流视频平台内容、四平台多屏同播直播（虎牙 / 斗鱼 / B站 / 抖音）以及你自己添加的 TVBox 订阅与 OpenList / WebDAV 网盘，并免登录直读番茄小说免费章节（支持听书朗读与自定义书源）、收听喜马拉雅有声书与播客（支持跨模式后台续播）。国内平台直连，海外平台走代理，互不干扰。

**简体中文** · [English](README.en.md)

[![最新版本](https://img.shields.io/github/v/release/margbug01/MyDouyin?style=flat-square&label=%E6%9C%80%E6%96%B0%E7%89%88%E6%9C%AC&color=fe2c55)](https://github.com/margbug01/MyDouyin/releases/latest) ![macOS 13+ Apple Silicon | Intel](https://img.shields.io/badge/macOS%2013%2B-Apple%20Silicon%20%7C%20Intel-111111?style=flat-square&logo=apple&logoColor=white) ![Windows 10/11 x64 | ARM64](https://img.shields.io/badge/Windows-10%20%7C%2011%20x64%20%7C%20ARM64-0078d4?style=flat-square) ![Go + MyGo](https://img.shields.io/badge/Go-MyGo%20Native-00add8?style=flat-square&logo=go&logoColor=white) [![Apache-2.0](https://img.shields.io/badge/License-Apache%202.0-2563eb?style=flat-square)](LICENSE)

[![Listed on Awesome MyGo](https://awesomemygo.dev/badge.svg)](https://awesomemygo.dev/apps/mydouyin)

**[下载最新版](https://github.com/margbug01/MyDouyin/releases/latest)** · [产品定义](#mydouyin-十模式桌面客户端是什么) · [对比传统方案](#为什么用-mydouyin-替代网页版electron-客户端或安卓模拟器) · [抖音](#抖音模式mydouyin引力场原生播放直播与评论) · [红果短剧](#红果短剧模式myhongguo电脑端免登录看免费短剧与漫剧) · [TikTok](#tiktok-模式mytiktokfor-you多语言字幕翻译直播与海外代理) · [哔哩哔哩](#哔哩哔哩模式mybili视频番剧分段弹幕直播与扫码登录) · [YouTube](#youtube-模式myyoutube纯-go-sabr-播放中英双语字幕与一键授权) · [人人视频](#人人视频模式myrenren美剧韩剧电影弹幕与原生续播) · [TVBox 影视](#影视模式mytvtvbox-订阅网盘直播与投屏) · [番茄小说](#番茄小说模式myfanqie免登录读免费章节听书分栏与自定义书源) · [聚合直播](#聚合直播模式mylive四平台多屏同播实时弹幕与小窗轮切) · [喜马拉雅](#喜马拉雅模式myximalaya有声书播客后台常驻续播与收听时长解锁) · [性能实测](#实测性能与资源占用数据) · [安装指南](#如何在-macos-与-windows-上安装与更新) · [路线图](ROADMAP.md) · [常见问题](#常见问题faq)

<br>

<img src="docs/screenshots/hero.webp" width="880" alt="MyDouyin 抖音桌面客户端引力场首页截图，展示极净瓷白浅色与纯黑黑洞深色双主题及左侧悬浮导航栏">

</div>

> [!IMPORTANT]
> MyDouyin 是个人开源项目，与抖音（Douyin）、红果短剧（Hongguo）、番茄小说（Fanqie Novel）、TikTok、字节跳动、哔哩哔哩（bilibili）、YouTube / Google、人人视频、虎牙直播、斗鱼直播及喜马拉雅（Ximalaya）没有任何官方关联。应用所有数据仅在本地运行和存储，不收集任何遥测或统计信息。请仅使用个人账号合理浏览，并遵守对应平台的服务条款。
>
> MyTV 模式不内置、不提供、也不推荐任何片源。影片、网盘与直播内容全部来自你自己添加的订阅和服务器，请自行确认其合法性。
>
> MyFanqie 模式仅直读免费章节，付费章节、付费故事与付费出版物保持锁定，不绕过任何付费鉴权。自定义书源与可选外部 HTTP Sidecar 均由用户自行提供，请自行确认其合法性。

## MyDouyin 十模式桌面客户端是什么

**MyDouyin** 是一款运行在 macOS 13 Ventura 及以上（Apple Silicon / Intel）与 Windows 10/11（x64 / ARM64）上的开源原生桌面客户端，把 **抖音**、**红果短剧**、**TikTok**、**哔哩哔哩**、**YouTube**、**人人视频**、**TVBox 影视**、**番茄小说**、**聚合直播（虎牙 / 斗鱼 / B站 / 抖音）** 与 **喜马拉雅** 收拢进同一个轻量化窗口。界面由 Go 与原生图形框架 [MyGo](https://github.com/egoist/mygo) 直接绘制，视频统一走系统原生硬件解码管线，小说提供原生排版阅读与听书朗读，有声书与播客支持跨模式常驻音频播放，不常驻 Chromium / Electron，也不需要安卓模拟器或外部脚本工具链。

| 属性 | 说明 |
| --- | --- |
| **十模式一体** | `MyDouyin`（`⌘1`）、`MyHongguo`（`⌘2`）、`MyTikTok`（`⌘3`）、`MyBili`（`⌘4`）、`MyYouTube`（`⌘5`）、`MyRenren`（`⌘6`）、`MyTV`（`⌘7`）、`MyFanqie`（`⌘8`）、`MyLive`（`⌘9`）、`MyXimalaya`（`⌘⇧0`），单窗秒切且状态互不干扰 |
| **支持系统** | macOS 13 及以上（Apple Silicon / arm64 与 Intel / x86_64）、Windows 10 / 11（x64 与 ARM64）；Android TV 版同步涵盖视频、聚合直播、番茄小说与喜马拉雅 |
| **视频解码与多屏直播** | 8 种视频/直播模式：macOS 原生 AVFoundation（零写盘硬解）；Windows 原生 Media Foundation + D3D11 GPU 纹理（无需 FFmpeg）；内置红果流式 CENC 解密、B 站 DASH→HLS 本地桥接、YouTube 纯 Go SABR 自适应流解析（无需 Node/Deno/yt-dlp）、人人视频阿里云 CDN 优先自动容灾、MyTV 的 MKV / TS 纯 Go 转封装与 m3u8 插播广告过滤，以及 MyLive 虎牙/斗鱼/B站/抖音四平台 `1x1 / 1x2 / 2x1 / 1+2 / 2x2` 多屏硬解同看 |
| **字幕与弹幕** | TikTok WebVTT 多语言字幕自动译中、YouTube 中英双语字幕与章节跳转、B 站长视频分段弹幕与 AI 字幕、抖音/红果实时弹幕，人人视频全部/精选弹幕列表与时间点跳转、MyTV 网盘同名 SRT / ASS 与 MKV 内嵌字幕，以及 MyLive 四平台 WebSocket 实时直播弹幕与互动面板 |
| **小说阅读与有声播客** | MyFanqie 免登录直读番茄免费章节（付费内容保持锁定），提供 5 种纸张主题、滚动/翻页/自动阅读、分栏伴读、离线缓存与 TXT 导出、声明式自定义书源及 TTS 听书；MyXimalaya 提供喜马拉雅推荐/分类/榜单/订阅、0.75x–3.0x 倍速、文稿抽屉、定时关闭、切去读小说时后台常驻续播，以及已登录账号的极速版免费收听时长兑换与诚实计量 |
| **网络代理隔离** | 海外网络代理由 TikTok、YouTube 与 MyTV 共用（TikTok 与 YouTube 留空时自动跟随系统代理，也可手动填 `http://` / `socks5://`）；MyTV 的视频流先直连、连不上才走代理，局域网与 Tailscale 地址始终直连；抖音、红果短剧、B 站、人人视频、番茄小说、聚合直播与喜马拉雅保持直连，不受海外代理设置影响 |
| **账号与隐私** | 红果与 MyTV 无需账号；番茄小说、聚合直播与喜马拉雅免登录可直接浏览与收看/收听公开内容（可选登录凭证均存于本机或系统钥匙串）；抖音、B 站、YouTube 与人人视频支持免登录看公开内容，各端登录会话分别存本机且互相独立；支持跨平台全局观看/阅读/收听历史，以及签名增量热更新（Delta Update） |

## 为什么用 MyDouyin 替代网页版、Electron 客户端或安卓模拟器

在桌面端同时追国内外多个视频平台、多开直播间、读网文或听有声书，常见痛点是浏览器多标签内存持续飙升、套壳客户端后台进程臃肿、红果短剧与番茄小说缺少完整原生电脑版被迫装安卓模拟器，以及国内外平台来回切代理互相打架。MyDouyin 用一套统一原生客户端把这些场景一次打通。

| 对比维度 | MyDouyin 十模式原生桌面端 | 浏览器网页版 | Electron 客户端 / 安卓模拟器 |
| --- | --- | --- | --- |
| **多平台覆盖** | 单窗口集成抖音、红果短剧、TikTok、B 站、YouTube、人人视频、TVBox 订阅、番茄小说、四平台聚合直播与喜马拉雅，快捷键一键切换，支持全来源搜索、全局历史、多屏同看直播与边读小说边听有声书 | 需常开多组标签页；红果短剧缺少完整桌面网页端；TVBox 订阅与跨平台四宫格直播没有原生网页版 | 通常只覆盖单一平台，看红果、TVBox 或刷 App 端小说与有声书常需开整套安卓虚拟机 |
| **打开首屏体验** | 抖音与红果默认进入「引力场」画布，配合本地快照秒开；未进入的模式懒加载零请求 | 打开即自动播放推荐流，后台多标签持续消耗资源 | 启动慢，后台常驻多个高内存进程 |
| **视频解码与依赖** | macOS 走 AVFoundation 零写盘硬解，Windows 走 Media Foundation；无需 FFmpeg / yt-dlp / Node | 浏览器持续写入媒体缓存，多开标签内存上涨 | 虚拟化或 Chromium 包装开销高，风扇与硬盘写入明显 |
| **国内外网络隔离** | TikTok、YouTube 与 MyTV 共用海外代理（自动识别系统代理或手动配置），MyTV 视频流先直连再回退代理，国内七种模式默认直连 | 依赖浏览器全局代理或第三方分流插件 | 往往全局走同一代理，国内与海外平台容易互相影响 |
| **内存占用** | macOS 1080p 原生解码约 **65 MB**；抖音/YouTube 按需轻量签名页闲置后自动销毁 | 长时间看视频易涨至数百 MB 至数 GB | 常驻内存普遍在 500 MB 至 2 GB 以上 |
| **桌面更新体验** | 应用内签名增量更新，顶部胶囊一键重启升级 | 无独立桌面更新 | 多需重新下载完整安装包 |

## 如何在十种模式之间一键切换

点击窗口左上角的品牌切换胶囊，或按下 `⌘1` 至 `⌘9` 与 `⌘⇧0`（Windows 为 `Ctrl+1` 至 `Ctrl+9` 与 `Ctrl+Shift+0`），即可在 **MyDouyin**、**MyHongguo**、**MyTikTok**、**MyBili**、**MyYouTube**、**MyRenren**、**MyTV**、**MyFanqie**、**MyLive** 与 **MyXimalaya** 之间自由切换。

- 十种模式共用「极净瓷白」浅色主题与「纯黑黑洞」深色主题，各自保留统一冷银瓷白家族图标、专属强调色与顶栏标题，macOS 与 Windows 顶栏品牌位置统一对齐。
- 跨平台**历史**（`hub.json`，可在左侧悬浮栏顶部打开）统一汇总十种模式的本地观看、阅读与收听记录，支持一键切回对应模式续播或续读；任意模式搜索下拉均共享「最近搜索」（支持单条删除或清空）与「在所有来源中搜索」。
- 顶栏右上角提供全局**窗口置顶**图钉按钮（十种模式通用），开启后以当前模式强调色高亮；置顶仅在当前会话生效，网页全屏下也可按 `⌘⇧T`（macOS） / `Ctrl+Shift+T`（Windows/Linux）随时切换。
- 网页全屏时支持缩窄窗口：当窗口收窄到不足以并排显示侧栏时，评论、选集与相关推荐自动转为右侧浮层不挤压画面；抖音、红果与 B 站均提供「贴合视频 / 去黑边」按钮一键贴合视频比例。
- 切换模式时自动保存观看、阅读或收听进度：视频模式切换会释放退出模式的播放器；**MyXimalaya** 支持跨模式常驻音频栏（切到 **MyFanqie** 看小说或浏览其他模式未播视频页时，有声书继续在窗口底部迷你播控条后台播放，一旦其他模式开始播放有声视频或 TTS 听书则自动礼貌暂停）。
- 各平台服务均采用懒初始化策略，仅在首次切入对应模式时才初始化，日常只用单一模式不会触发其他平台的网络请求（也不会在冷启动时被动访问系统钥匙串）。

## 抖音模式（MyDouyin）：引力场、原生播放、直播与评论

MyDouyin 的抖音模式为桌面端提供完整的刷视频、看直播、逛主页与评论区互动体验，同时通过引力场首页、原生硬解和按需签名控制内存与磁盘占用。

<div align="center">

<img src="docs/screenshots/player.webp" width="880" alt="MyDouyin 抖音原生视频播放页截图，展示 1080p 原生视频画面、右侧关注点赞评论收藏互动栏与底部实时弹幕控制条">

</div>

| 功能模块 | 具体能力 |
| --- | --- |
| **引力场首页（Orbit）** | 启动进入居中搜索框与 8 张错落视频卡片，支持一键切换「精选 / 关注 / 稍后 / 历史」、鼠标滚轮或触控板无重复换批、纯静搜索、抖音热搜，以及本地未看环快照秒开首屏。 |
| **原生点播与跳过直播** | 支持上下平滑切视频、`W/A/S/D` 与方向键播控、按住 `→` / `D` 2 倍速、清晰度与倍速切换、连播、清屏、听抖音、小窗播放、网页全屏「贴合视频」与系统全屏；可在「设置 → 播放 → 跳过直播」自动过滤视频流中的直播间。macOS 与 Windows 均支持播放时预热下一条视频。 |
| **直播间观看与互动** | 覆盖直播频道与直播间，支持多档位 H.264 清晰度（原画 / 蓝光 / 超清 / 高清 / 标清 / 智能）、主备 CDN 线路自动容灾切换，以及实时弹幕、直播评论和常规礼物送出。 |
| **评论区、带图与链内直达** | 虚拟化滚动评论列表与楼中楼展开回复、抖音官方表情面板、文件选图/粘贴截图/拖拽上传带图评论、高清原图查看器（缩放、切换、复制与保存）；评论及简介中的抖音视频、笔记、用户主页、`@` 提及与 `v.douyin.com` 短链均可直接在应用内打开。 |
| **完整频道与观看历史** | 覆盖精选分区、推荐、关注、朋友、直播、短剧、合集、作者主页、我的作品/喜欢/收藏/观看历史/稍后再看、私信（只读）与通知；侧栏按窗口宽度自适应（340 / 380 / 420），视频观看满 2 秒自动攒批上报观看历史。 |
| **按需轻量签名与单实例** | 仅在点赞、收藏、关注、发评论、发弹幕等写操作时拉起约 80 MB 的轻量签名页，闲置 10 秒自动释放；单实例运行防止多开互踢登录态。 |

## 红果短剧模式（MyHongguo）：电脑端免登录看免费短剧与漫剧

MyHongguo 是内置在 MyDouyin 中的红果短剧电脑端模式（`⌘2` / `Ctrl+2` 进入），支持在 Mac 与 Windows 上免登录、免安卓模拟器直接浏览和播放红果免费短剧与漫剧，包含双星引力场首页、榜单分类、流式加密解密、弹幕评论与本地追剧续播。

<div align="center">

<img src="docs/screenshots/hongguo-orbit.webp" width="880" alt="MyHongguo 红果短剧双星引力场首页截图，左侧真人剧浅色主题翼与右侧漫剧深色主题翼环绕居中搜索栏">

<br>

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/hongguo-detail.webp" alt="MyHongguo 红果短剧详情页截图，展示竖版海报、热度与分类标签、主演列表、分组选集和剧评">
      <br><sub>红果剧集详情 · 分组选集 · 剧评</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/hongguo-player.webp" alt="MyHongguo 红果短剧原生播放页截图，展示实时 CENC 解密画面、播放控制栏与右侧选集评论弹幕抽屉">
      <br><sub>原生短剧播放 · 选集 / 评论 / 弹幕抽屉</sub>
    </td>
  </tr>
</table>

</div>

| 功能模块 | 具体能力 |
| --- | --- |
| **红果双星引力场** | 围绕 3:4 竖版海报构建左右双翼首页（左翼真人剧暖红氛围光、右翼漫剧靛紫氛围光），支持 `双星 / 真人剧 / 漫剧 / 追剧` 四种视图、点击翼头聚焦单频道、滚轮翻批、搜索联想与短剧热搜，并缓存首屏快照。 |
| **全频道找剧与排行** | 侧边悬浮导航涵盖「引力场 / 发现 / 榜单 / 分类 / 上新 / 追剧」。发现页提供推荐、真人剧、漫剧；榜单涵盖剧集榜与演员榜；分类页支持多维条件筛选；搜索页支持按真人剧、漫剧、AI剧、影视剧过滤并直达演员主页。追剧页无收藏时默认打开「最近观看」。 |
| **详情页缓存与首集预热** | 展示评分、热度、状态标签、主演跳转、简介、多季切换、分组选集、剧评与楼中楼回复及相关推荐。内置近期 16 部剧集的 5 分钟内存缓存，选集加载后后台预解析并预热目标集，点「开始播放」跳过解析等待。 |
| **流式解密与连播体验** | 匿名解析播放地址并内置纯 Go 流式 ISO-BMFF CENC（AES-128-CTR）回环解密。首轮 512 KiB 单次探测拉齐 `moov` 与开篇关键帧，75% 进度预解析并预热下一集、播完自动连播；支持网页全屏「贴合视频」与窄窗浮层抽屉。 |
| **弹幕、评论与本地追剧** | 播放页右侧抽屉集成选集、本集评论、剧评与弹幕列表（点击弹幕跳转对应时间点），画面实时渲染避让弹幕。本地持久化「我的追剧」与「最近观看」，每 2 秒后台落盘断点并支持一键续播。 |
| **跨平台 HEIC 封面与直连** | macOS 通过系统 ImageIO、Windows 通过内置纯 Go `h265/heic` 解码红果签名 HEIC 封面并转存紧凑 JPEG 缓存。默认「绕过系统代理直连」，支持自定义远端签名服务与一键重置匿名设备。 |

## TikTok 模式（MyTikTok）：For You、多语言字幕翻译、直播与海外代理

MyTikTok 是品牌切换菜单中的第三个模式（`⌘3` / `Ctrl+3` 进入），复用 MyDouyin 原生短视频界面与硬解播放器，同时提供 WebVTT 多语言字幕自动译中文、文案翻译以及与 YouTube 共用的海外代理链路。

| 功能模块 | 具体能力 |
| --- | --- |
| **For You 与频道浏览** | 支持刷 For You 推荐流、关注、搜索、作者主页与 TikTok 直播，复用 MyDouyin 的引力场、跳过直播与原生播控体验；切回 MyDouyin 时两边的页面栈与账号状态各自独立保留。 |
| **多语言字幕与文案翻译** | 自动加载并原生叠加渲染视频自带的 WebVTT 多语言字幕，非中文字幕默认自动译成中文；外语视频文案下方提供「查看翻译 / 查看原文」。可在「设置 → 播放 → 字幕」分别开关。 |
| **评论与社交互动** | 支持浏览评论区与展开楼中楼回复、点赞、收藏、关注与发表评论，内置 X-Bogus 签名支持。 |
| **海外代理与区域设置** | 留空时自动识别系统代理（macOS 读取网络代理设置、Windows 读取 Internet 选项，代理开关 5 秒内自动跟进），也可在设置中手动填写 `http://` / `socks5://` 海外代理（与 MyYouTube 共用）并指定 TikTok 区域。代理**仅作用于海外模式**，不影响抖音、红果、B 站、人人视频与番茄小说。 |
| **多种登录方式与会话隔离** | 支持应用内网页、扫码或邮箱登录，也支持外部浏览器完成通行密钥登录后从剪贴板导入 cURL 或 Cookie-Editor JSON。TikTok 会话独立持久化，与抖音登录互不干扰。 |

## 哔哩哔哩模式（MyBili）：视频、番剧、分段弹幕、直播与扫码登录

MyBili 是品牌切换菜单中的第四个模式（`⌘4` / `Ctrl+4` 进入），以同一套原生界面与系统硬件解码观看 B 站，左侧悬浮导航轨提供 **首页、动态、热门、排行榜、番剧、直播、我的** 七个入口。

| 功能模块 | 具体能力 |
| --- | --- |
| **浏览、宽卡与搜索** | 首页推荐与分区、热门、排行榜、番剧影视索引；排行榜、观看历史与稍后再看采用双栏宽卡片布局。搜索支持联想词、热搜，也可直接粘贴 BV 号直达播放。 |
| **原生播放与网页全屏** | B 站 DASH 音视频分轨经本地代理桥接为 HLS，macOS 走 AVFoundation、Windows 走 Media Foundation 硬解；支持清晰度、倍速、多 P 与番剧选集、AI 字幕（需登录）、播放进度回传 B 站；播放条按窗口宽度自适应收起次要按钮，网页全屏支持「去黑边 / 贴合视频」与窄窗浮层侧栏。 |
| **长视频分段弹幕** | 弹幕按每 6 分钟一段（每段 3000 条、最多 60 段）加载，长视频后半段弹幕不断档；支持悬停暂停阅读并在松开后自然续飞避撞，侧栏提供独立「弹幕」列表标签与实时弹幕发送。 |
| **评论区与链内直达** | 支持点赞、投币、一键三连、收藏夹与关注 UP 主；评论区完整展示表情、`@`、等级、大会员、置顶与带图评论（应用内高清看图器直开）；评论与简介中的 B 站视频、UP 主空间、番剧、直播间、`b23.tv` 短链、纯 BV 号与蓝色搜索词均在应用内直接打开。 |
| **直播与 UP 主空间** | 直播推荐与搜索，WebSocket 实时弹幕与醒目留言，画质切换与直播间发言；点击头像或昵称进入 UP 主空间，返回后继续播放原视频。 |
| **独立扫码登录** | 应用内扫码登录，会话保存在本机 `bilibili-session.json`；登录后解锁动态、观看历史、收藏夹与完整账号互动，与其他模式互相独立。 |

## YouTube 模式（MyYouTube）：纯 Go SABR 播放、中英双语字幕与一键授权

MyYouTube 是品牌切换菜单中的第五个模式（`⌘5` / `Ctrl+5` 进入），提供原生 16:9 播放页、纯 Go SABR 自适应流解析、中英双语字幕与零门槛 OAuth2 授权登录，左侧悬浮导航轨提供 **首页、探索、订阅、直播、我的** 五个入口。

| 功能模块 | 具体能力 |
| --- | --- |
| **首页、探索、频道与直达搜索** | 首页推荐、探索分区（音乐、新闻、课程、体育、直播）、订阅动态、直播墙以及「我的」（观看历史、稍后观看、赞过）；搜索支持联想词，也可以直接粘贴 YouTube 视频链接或视频 ID 打开播放；支持进入频道主页浏览视频并订阅。 |
| **纯 Go SABR 原生硬解** | 内置纯 Go YouTube SABR（Server ABR）自适应流解析，macOS 走 AVFoundation、Windows 走 Media Foundation 硬件解码（自动匹配设备支持的 AV1 / H.264 硬解），**无需安装 Node、Deno、yt-dlp 或 FFmpeg**；仅在需要铸造 BotGuard PoToken 与计算签名时按需拉起轻量隐藏 WebView，闲置 3 分钟自动销毁。支持画质切换、倍速、网页全屏与系统全屏。 |
| **中英双语字幕与右侧抽屉** | 自动拉取视频多语言字幕并支持外语字幕翻译，播放菜单可一键切换「中英双语字幕 / 仅显示译文 / 关闭字幕」；右侧抽屉整合评论（含楼中楼回复展开）、视频章节跳转与相关推荐。 |
| **零门槛登录与账号互动** | 采用 YouTube TV OAuth2 设备授权：点击「一键前往浏览器登录」（自动复制授权码并打开预填授权页）或手机扫码确认即可完成登录，会话存于本机 `youtube-session.json`。登录后同步个性化首页、订阅更新、历史、稍后观看与赞过，支持点赞、订阅频道与加入稍后观看。 |
| **海外代理与直播说明** | 与 MyTikTok 共用海外网络代理（留空自动识别系统代理，也可手动配置 `http://` / `socks5://`），不影响国内五端直连。macOS 支持观看 YouTube 直播；Windows 因 SABR 直播时间轴切分差异暂不支持直播，会提示改用浏览器打开。 |

## 人人视频模式（MyRenren）：美剧韩剧电影、弹幕与原生续播

MyRenren 是品牌切换菜单中的第六个模式（`⌘6` / `Ctrl+6` 进入），以纯 Go 协议直连与原生硬件解码在桌面端追美剧、韩剧、日剧、电影与动漫，左侧悬浮导航轨提供跨平台**历史**以及 **首页、分类、榜单、我的** 入口。

| 功能模块 | 具体能力 |
| --- | --- |
| **首页频道与海报书架** | 顶部横向频道导航覆盖精选、美剧、韩剧、日剧、电影、动漫等分区，搭配横幅轮播与 2:3 竖版影视海报书架，完整呈现评分、角标与更新状态标签。 |
| **多维分类筛选与双层榜单** | 「分类」提供剧集类型、地区、年份、题材与排序多行筛选胶囊并支持一键重置；「榜单」支持总榜与子榜双层切换，采用双栏宽卡片展示排名奖牌、评分与简介。 |
| **跨源搜索与人人热搜** | 顶部搜索框接入各模式共享的「最近搜索」（支持单条删除与清空）和「在所有来源中搜索」，同时提供防抖搜索联想与人人视频热搜（点击直接开播或搜索）。 |
| **原生播放与自动容灾** | 纯 Go 人人视频客户端直连拉流，macOS 走 AVFoundation、Windows 走 Media Foundation 硬件解码，优先阿里云 CDN 直连并自动切换备用线路；支持多季与分组选集、播完自动连播、清晰度档位（SD / HD / 4K）、VIP 片头广告自动跳过、网页受限剧集自动回退预告片、0.5x–2x 倍速、网页全屏、系统全屏与 `Space` / `↑↓` / `←→` 播控快捷键。 |
| **选集、评论、弹幕与推荐抽屉** | 播放页右侧抽屉集成 **选集**、**评论**（热门/最新排序与楼中楼展开回复）、**弹幕**（全部/精选切换，点击弹幕跳转对应时间点）与 **推荐** 四个标签，配合实时画面弹幕叠加。 |
| **免登录观看与零复制登录** | 公开剧集免登录即可浏览和播放；需要高清画质或云端同步时，可在应用内通过 **手机号短信验证码（内置数美滑块验证）**、**安卓 App 扫码登录** 或 **应用内网页自动登录** 完成登录，无需手动复制 Token。会话以 `0600` 权限存于本机 `renren-session.json`（与其他模式独立），登录后在「我的」同步云端观看历史与我的收藏，同时写入本机跨平台全局历史。国内直连，不受海外代理影响。 |

## 影视模式（MyTV）：TVBox 订阅、网盘、直播与投屏

MyTV 是品牌切换菜单中的第七个模式（`⌘7` / `Ctrl+7` 进入），用纯 Go 实现 TVBox 客户端，在电脑上直接使用电视盒子生态的订阅，并能播放自己 OpenList（AList）或 WebDAV 网盘里的视频。左侧悬浮导航轨提供跨平台**历史**以及 **发现、片库、网盘、直播、我的** 入口。

MyTV 自己不带影片。第一次进入时，在「片源管理」里添加订阅、网盘或直播源后才能看片和搜索。

| 功能模块 | 具体能力 |
| --- | --- |
| **TVBox 订阅导入** | 粘贴订阅链接或整段 JSON 配置，兼容 FongMi 格式的加密配置与多仓库订阅。支持 T4 接口与 CMS（type 0 / 1，JSON 与 XML）站点；整份配置载入成功后才保存，载入失败不会留下坏记录。 |
| **alist-tvbox 对接** | 填写 alist-tvbox 后台「系统配置 → T4 接口」里的 `/t4/{token}` 地址，阿里、夸克、115 网盘和插件源都能用。PG 订阅（`/sub/pg`）里大多是安卓站点，装好安卓源引擎后可以用。 |
| **网盘直连播放** | 连接 OpenList（AList，账号密码或 Token）或 WebDAV（群晖、坚果云等），在应用内浏览目录、按文件名搜索并直接播放，自动加载同名 SRT / ASS 字幕。MKV 文件由内置纯 Go 转封装成 fMP4 后交给系统播放器，不用装解码器。 |
| **发现页与全网搜片** | 发现页默认使用豆瓣热门片单；在「设置 → MyTV」填写 TMDB 密钥后改用 TMDB 片单与高清海报。搜索一次并发查询所有片源并显示进度，搜索记录可单条删除或清空；MyTV 也加入了顶部「在所有来源中搜索」与全局历史。 |
| **原生播放与去广告** | macOS 走 AVFoundation、Windows 走 Media Foundation 硬件解码。支持多线路与选集（当前线路不可用时自动切换下一条）、倍速、跳过片头片尾、m3u8 插播广告过滤、外挂字幕与在线字幕搜索（简体中文、英文）；部分影片可一键匹配英语原声的「4K 海外源」，匹配不到时自动切回站内源。 |
| **直播源** | 添加 M3U 或 TXT 直播源后，在「直播」里按频道分组（M3U 的 `group-title`）切台观看。 |
| **投屏与外部播放器** | 自动发现局域网中的 DLNA（UPnP）电视并投屏，播放页显示投屏状态，可随时停止。也可以把当前视频交给本机已安装的外部播放器：macOS 识别 IINA、mpv、Infuse、VLC 与 Movist Pro，Windows 识别 PotPlayer、mpv、VLC 与 MPC-HC。 |
| **网盘扫码登录** | 订阅里的网盘爬虫要求扫码时，应用内直接弹出二维码；订阅带配置站时，播放失败后的「重新扫码」会替你打开配置站里对应网盘的登录入口，关掉登录弹窗后自动重播。 |
| **可选的安卓源引擎** | 订阅里的安卓 JAR / 脚本站点（type 3）需要另装安卓源引擎，普通订阅、网盘与直播用不到。在「设置 → MyTV」点「一键安装」，或点片源提示条里的「安装安卓源引擎」即可，安装包自带 Java，不用另装（macOS 约 110 MB，Windows 约 210 MB，Windows 版还带 Python、Node 与 PHP 运行时）。引擎是独立进程，基于 GPL-3.0 的 [xiugou-tv](https://github.com/qfw66/xiugou-tv)，不打包进 MyDouyin；也可以用 `./scripts/build-tvbox-engine.sh` 自己构建，再在「手动配置」里填本地 `.zip` 路径。引擎在需要时才启动，随应用退出；Windows 优先使用 `javaw.exe`，不弹控制台窗口。 |

## 番茄小说模式（MyFanqie）：免登录读免费章节、听书、分栏与自定义书源

MyFanqie 是品牌切换菜单中的第八个模式（`⌘8` / `Ctrl+8` 进入），面向 **macOS 13+（Apple Silicon / Intel）** 与 **Windows 10/11（x64 / ARM64）** 桌面端；Android TV 版提供推荐、书架、最近在读、排行与全屏阅读器（遥控器左右键翻页，翻到章末自动进下一章，记住读到哪一段）。左侧悬浮导航轨提供 **书架、书城、榜单、历史** 四个入口，阅读记录与搜索同时接入全局跨模式历史与全来源搜索。

MyFanqie 仅直读免费章节；付费章节、付费故事与付费出版物保持锁定，不绕过任何付费鉴权。自定义书源与可选外部 HTTP Sidecar 均由用户自行配置。

| 功能模块 | 具体能力 |
| --- | --- |
| **免登录直读免费章节** | 无需扫码登录、无需安卓模拟器即可直接读取目录与免费章节正文，必要时自动回退网页接口；付费章节、付费故事与付费出版物保持锁定，绝不绕过付费鉴权。 |
| **书城浏览与跨端联动** | 覆盖 **书架**、**书城**（`推荐 / 热门 / 出版 / 分类`）、**榜单**、**搜索**（带只读回退）与本地 **历史**，并接入跨模式统一搜索（「在所有来源中搜索」）与全局历史（`hub.json`）；支持与红果短剧双向联动（`阅读原著` / `搜改编短剧` / `搜改编漫剧`）。 |
| **原生阅读器与分栏伴读** | 支持字号（13–32 px）、行距（1.30–2.40 倍）、页宽（520–1200 px）、首行缩进开关、5 种纸张主题（`跟随 / 素纸 / 羊皮 / 护眼 / 夜间`）、`滚动 / 翻页` 双模式、下一章预取、书签、章内与已缓存全书查找、WOFF/TTF 回退字体（本地解包 WOFF 为 TTF），以及**分栏副栏阅读**（主栏看视频的同时在右侧副栏读小说，未放大时自动屏蔽阅读器窗口快捷键，不抢占主栏播放器按键）。 |
| **听书朗读（TTS）** | 阅读器工具栏点击「听书」弹出底部悬浮播控条，支持当前段落高亮与自动滚动跟随、章末自动续读下一章（遇锁定章节自动停止提示）、不变调 `0.5x–2.0x` 倍速（`mygo/audio`）与系统媒体控制（`mygo.NowPlaying`）。默认内置**本机离线系统语音**（macOS / Windows），并可选配置 **OpenAI 兼容 `/v1/audio/speech`** 接口（API Key 仅存于系统钥匙串、附带第三方语音隐私提示，失败时可自动降级回系统离线语音）及独立 LRU 磁盘音频缓存（默认 200 MiB）。注：暂不包含番茄官方服务端听书音色。 |
| **账号、备份与 WebDAV 同步** | 可选番茄网页账号登录（凭证仅存于系统钥匙串），用于回退读取、查看本人已购 / SVIP 内容，以及**仅限内置 `fanqie` 书源**的云端书架同步（本地自定义书源书籍保持严格隔离、不上传云端）。支持书架与书签的 JSON 导出 / 导入（合并恢复），以及随「设置 → WebDAV 备份」同步可选的书架 / 书签与自定义书源备份文件。 |
| **外部 Sidecar 与自定义书源** | 支持对接用户自备的外部 HTTP Sidecar（Bearer Token 存于系统钥匙串）；支持无 JS 的声明式 JSON / 正则自定义书源，可通过本地文件、粘贴文本或带 SSRF 防护的 URL 导入（不执行脚本，明确拒绝 / 不支持 Legado 含 JS 书源）。 |
| **离线缓存、TXT 导出与快捷键** | 内置有上限的本地 LRU 磁盘缓存（默认 `100 MiB`，可调或设为 `0` 关闭）；支持可选的限速整本章节缓存（「缓存全部」，自动跳过已缓存与锁定章节）与 UTF-8 TXT 导出（「导出 TXT」，仅导出本地已缓存的可读章节）；阅读器快捷键可在「设置 → 快捷键」中独立自定义。 |

## 聚合直播模式（MyLive）：四平台多屏同播、实时弹幕与小窗轮切

MyLive 是品牌切换菜单中的第九个模式（`⌘9` / `Ctrl+9` 进入），将 **虎牙直播**、**斗鱼直播**、**哔哩哔哩直播** 与 **抖音直播** 聚合进同一个原生硬件解码工作台，无需打开四个网页标签页即可单屏专注或四宫格同看赛事与主播。

| 功能模块 | 具体能力 |
| --- | --- |
| **五种多宫格布局与互换** | 顶栏一键切换 `1x1`（单屏专注）、`1x2`（左右双屏）、`2x1`（上下双屏）、`1+2`（主副三屏）与 `2x2`（四宫格同看）布局；双击任一画面快速放大或进网页全屏，支持任一副格「与 #1 主画面互换」而不重新缓冲，以及直接拖入右侧分屏副栏。 |
| **四平台聚合搜索与关注分组** | 左侧栏统一管理虎牙、斗鱼、B 站与抖音主播订阅，后台每 90 秒轮询开播状态并置顶在线直播间；支持自定义分组（如赛事、主机、户外），以及四平台并发搜索或直接输入房间号/直播间链接开播。 |
| **单格独立播控、300% 音量与弹幕** | 每个画面配有独立悬浮渐变底栏（静止 2.5 秒自动隐藏），支持线路/画质切换、适应/铺满、单格弹幕开关与字号透明度调节、单格独立静音与 `0%–300%` 音量增益（滚轮直调，`100%` 一键复位），以及右侧实时 WebSocket 弹幕互动抽屉。 |
| **小窗轮切与四端账号登录** | 支持独立悬浮小窗播放（滚轮或 `↑`/`↓` 直接在当前在播的多个直播格之间轮切）；公开直播免登录即可观看，需要最高原画或发弹幕时支持虎牙原生扫码、斗鱼扫码/Cookie 与复用 B 站/抖音本机会话。 |

## 喜马拉雅模式（MyXimalaya）：有声书、播客、后台常驻续播与收听时长解锁

MyXimalaya 是品牌切换菜单中的第十个模式（`⌘⇧0` / `Ctrl+Shift+0` 进入），用纯 Go 客户端与原生音频管线在桌面端与 Android TV 端收听喜马拉雅有声小说、相声评书、历史人文、儿童故事与播客节目，左侧悬浮导航轨提供跨平台**历史**以及 **推荐、分类、榜单、订阅** 四个入口。

| 功能模块 | 具体能力 |
| --- | --- |
| **推荐、分类、榜单与跨源搜索** | 覆盖个性化/精选推荐、全部分类多维筛选（综合 / 最新 / 最热排序）、热门有声榜单，以及专辑与声音双标签搜索；搜索历史与收听记录同步接入顶部「在所有来源中搜索」与跨平台全局历史（`hub.json`）。 |
| **专辑详情、文稿与选集播放** | 展示专辑评分、播放量、主播信息、简介与每页 200 集的分页选集列表（支持正序/倒序切换与续播定位），单集支持展开查看声音文稿（Manuscript）抽屉。 |
| **常驻底栏、倍速与跨模式后台续播** | 底部常驻 76 px 音频播控栏（并接入系统媒体中心 `NowPlaying`），支持 `0.75x–3.0x` 七档不变调倍速、定时关闭（15 / 30 / 60 分钟或播完本集）、音量与响度均衡；切去 **MyFanqie** 看小说或浏览其他模式未播视频页时，**自动在窗口底部保留迷你音频条继续后台播放**，直至其他模式启动有声视频或 TTS 时自动暂停让路。 |
| **扫码登录、云订阅与免费时长兑换** | 免费公开专辑免登录即可收听并保存在本机订阅与历史；应用内支持喜马拉雅 App 扫码或 Cookie 登录（凭证安全持久化），登录后同步云端订阅专辑，并支持以极速版免费福利收听时长兑换 VIP / 付费章节播放授权（桌面端与 TV 端均按真实收听时长诚实计量核销，绝不伪造零扣费）。 |

## 实测性能与资源占用数据

以下关键指标均来自本仓库实测记录，完整测试方法见 [PERFORMANCE.md](PERFORMANCE.md) 与 [CHANGELOG.md](CHANGELOG.md)：

- **macOS 1080p 解码内存约 65 MB**：改用 `AVPlayerLayer` 原生视频层后，系统解码进程 `VTDecoderXPCService` 物理内存由约 180 MB 降至约 65 MB。
- **macOS 刷视频零写盘**：通过 `AVURLAssetUsesNoPersistentCacheKey` 禁用系统持久媒体磁盘缓存，消除此前连看 8 条视频向 `$TMPDIR/MediaCache` 写入约 300 MB 的问题。
- **按需轻量签名页自动释放**：抖音写操作签名页约 80 MB（闲置 10 秒自动销毁）；YouTube 隐藏 WebView 仅在铸造 PoToken / 解析播放签名时按需拉起，闲置 3 分钟自动销毁。
- **长列表与高并发封面可控占用**：网格与评论采用虚拟化按需渲染，封面支持 12 路并发下载与 4 路并发解码，按显示尺寸缩放并在上传 GPU 后立即释放 CPU 像素内存。
- **起播与切集延迟优化**：红果 CENC 首轮探测 512 KiB 一次覆盖实测 252 KiB 的 `moov` 盒；Windows 代理点播预检缓存前 256 KiB 头部字节；HTTP 传输连接池提升至 `MaxIdleConnsPerHost=16`，减少并发封面与分段拉流的重复 TLS 握手。

## 如何在 macOS 与 Windows 上安装与更新

### macOS（Apple Silicon / Intel）安装步骤

1. 直接下载最新安装包（Cloudflare 加速源 `https://dl.imclawd.tech/mydouyin/`，或前往 [GitHub Releases](https://github.com/margbug01/MyDouyin/releases/latest)），获取对应芯片的安装包（需要 macOS 13 Ventura 及以上，macOS 12 Monterey 及更早版本暂不支持）：Apple Silicon（M 系列）选 `mydouyin-<版本>-arm64.dmg`，Intel 芯片选 `mydouyin-<版本>-amd64.dmg`。不确定的话，点左上角苹果菜单 →「关于本机」，「芯片」一栏写 Apple M 开头的是 Apple Silicon，「处理器」一栏写 Intel 的是 Intel。
2. 双击打开 `.dmg`，将 **MyDouyin.app** 拖入「应用程序（Applications）」目录。
3. 首次打开若因应用未做 Apple 官方公证被系统拦截，在「系统设置 › 隐私与安全性」底部点击「仍要打开」，或在终端执行：

```sh
xattr -dr com.apple.quarantine /Applications/MyDouyin.app
```

4. 后续有新版本发布时，应用自动检查 Cloudflare R2 更新源，窗口右上角出现更新胶囊后点击即可查看更新日志、下载签名增量包并自动重启完成升级。

### Windows 10 / 11（x64 / ARM64）安装步骤

1. 直接下载对应架构的安装程序或免安装压缩包（Cloudflare 加速源 `https://dl.imclawd.tech/mydouyin/`，或前往 [GitHub Releases](https://github.com/margbug01/MyDouyin/releases/latest)）：
   - **x64（Intel / AMD 处理器）**：`mydouyin-setup-<版本>-amd64.exe` 或 `mydouyin-<版本>-windows-amd64.tar.gz`
   - **ARM64（骁龙等 ARM 处理器）**：`mydouyin-setup-<版本>-arm64.exe` 或 `mydouyin-<版本>-windows-arm64.tar.gz`
   - 也可以在 PowerShell 中一行安装（脚本会自动识别 x64 / ARM64 架构）：
     ```powershell
     irm https://dl.imclawd.tech/mydouyin/install.ps1 | iex
     ```
2. 直接运行即可播放各模式视频并显示 HEIC 封面，**无需安装 FFmpeg、yt-dlp 或微软商店 HEIF 扩展**。红果短剧只提供 HEVC(H.265) 视频，没装 HEVC 解码器的电脑在播放时点「一键安装」即可装上微软官方免费的 HEVC 视频扩展。若使用 Windows N / KN 精简版，请先在「设置 › 应用 › 可选功能」中安装 Media Feature Pack。
3. 首次运行若触发 Windows SmartScreen 拦截，点击「更多信息 › 仍要运行」；如需校验文件完整性，可比对附带的 `SHA256SUMS`。

### Linux（x86_64，实验性）安装步骤

1. 从 Cloudflare 加速源 `https://dl.imclawd.tech/mydouyin/` 或 [GitHub Releases](https://github.com/margbug01/MyDouyin/releases/latest) 下载对应包：Debian / Ubuntu 用 `mydouyin_<版本>_amd64.deb`，Fedora / openSUSE 用 `mydouyin-<版本>-1.x86_64.rpm`，其他发行版用 `mydouyin-<版本>-linux-amd64.tar.gz`；也可以一行安装：

```sh
curl -fsSL https://dl.imclawd.tech/mydouyin/install.sh | sh
```

2. 需要系统装好 GTK3、WebKitGTK 4.1 和 GStreamer 插件（各发行版的安装命令见下文「Linux（社区实验性适配）从源码编译与运行」）。视频走 GStreamer，有 VA-API / NVDEC 硬解时自动启用；只支持 H.264 硬解的老显卡可以用 `MYDOUYIN_PREFER_H264=1` 启动。
3. 目前只在 CachyOS + Wayland + AMD 780M 上实测过，其他发行版遇到问题欢迎提 issue。

### Android TV（实验性）安装步骤

> Android TV 版包含 8 种视频模式与番茄小说阅读器，读书的进度存在电视本机，不和电脑同步。

1. 从 Cloudflare 加速源或 [GitHub Releases](https://github.com/margbug01/MyDouyin/releases/latest) 下载 APK：不确定就装 `mydouyin-tv-<版本>-universal.apk`（体积大一些，ARM 的电视和盒子都能装）；确定电视跑的是 64 位系统可以装更小的 `arm64-v8a`，32 位系统装 `armeabi-v7a`（不少电视芯片是 64 位、系统却是 32 位，装错会提示无法安装）。x86 的盒子暂不支持。
   - **Android 5.1（API 22）的老电视**装 `mydouyin-tv-api22-<版本>-<架构>.apk`（同样分 `arm64-v8a`、`armeabi-v7a`、`universal`）。它是独立的应用（包名 `dev.margbug.mydouyin.tv.legacy`），可以和正式版同时装。系统自带的 WebView 太老，网页登录和 YouTube 可能用不了，请用扫码或「桌面伴侣」登录。
2. 用 U 盘或局域网传到电视上安装（需要在电视设置里允许安装未知来源的应用），或电脑上执行 `adb install mydouyin-tv-<版本>-universal.apk`。
   - **TCL / 雷鸟国行电视**（2023 年后的 Android 11 固件）：系统安装器自带一层校验，所有 `adb install` / `pm install` 一律报 `INSTALL_FAILED_VERIFICATION_FAILURE`，日志里会出现 `OverseasAppConfig: Verifying begin`。这一层拦的是安装方式，跟包名、签名、APK 内容都没关系，所以改包名、重签都没用。MyDouyin 电视版是普通应用（不当桌面），从电视界面装是放行的：APK 拷到 U 盘插上电视，用「电视卫士 → 应用安装」（或电视上已装好的文件管理器、当贝市场等）打开安装。如果停用过电视卫士（`com.tcl.guard`），先 `adb shell pm enable com.tcl.guard` 恢复。只能走 adb 的话，社区实测可以临时停用系统安装器再装，**装完必须立刻恢复**：
     ```bash
     adb shell pm disable-user --user 0 com.android.packageinstaller
     adb install -r mydouyin-tv-<版本>-armeabi-v7a.apk
     adb shell pm enable --user 0 com.android.packageinstaller
     ```
3. 想让电视用电脑上的订阅、登录和观看记录：在电脑版「设置 → 客厅电视」打开「客厅伴侣服务」，再在电视侧边栏的「桌面伴侣」里输入电脑上显示的配对码（5 分钟内有效）。

### 常用快捷键一览

| 操作 | 快捷键 |
| --- | --- |
| 切换到抖音模式（MyDouyin） | `⌘1`（macOS） / `Ctrl+1`（Windows） |
| 切换到红果短剧模式（MyHongguo） | `⌘2`（macOS） / `Ctrl+2`（Windows） |
| 切换到 TikTok 模式（MyTikTok） | `⌘3`（macOS） / `Ctrl+3`（Windows） |
| 切换到哔哩哔哩模式（MyBili） | `⌘4`（macOS） / `Ctrl+4`（Windows） |
| 切换到 YouTube 模式（MyYouTube） | `⌘5`（macOS） / `Ctrl+5`（Windows） |
| 切换到人人视频模式（MyRenren） | `⌘6`（macOS） / `Ctrl+6`（Windows） |
| 切换到影视模式（MyTV） | `⌘7`（macOS） / `Ctrl+7`（Windows） |
| 切换到番茄小说模式（MyFanqie） | `⌘8`（macOS） / `Ctrl+8`（Windows） |
| 切换到聚合直播模式（MyLive） | `⌘9`（macOS） / `Ctrl+9`（Windows） |
| 切换到喜马拉雅模式（MyXimalaya） | `⌘⇧0`（macOS） / `Ctrl+Shift+0`（Windows） |
| 按顺序循环切换模式 | `M` |
| MyFanqie 阅读器快捷键（翻章、翻页、目录、书签、听书、查找） | 可在「设置 → 快捷键」自定义 |
| 切换窗口置顶（支持网页全屏） | `⌘⇧T`（macOS） / `Ctrl+Shift+T`（Windows/Linux） |
| 播放 / 暂停当前视频或短剧 | `Space`（空格） |
| 切换上一条 / 下一条视频，或上一集 / 下一集 | `↑` / `↓` 或 `W` / `S` |
| 后退 / 前进 5 秒（按住 `→` 或 `D` 2 倍速播放） | `←` / `→` 或 `A` / `D` |
| 点赞 / 评论 / 收藏 / 作者主页 / 关注 / 稍后再看（抖音、TikTok） | `Z` / `X` / `C` / `F` / `G` / `L` |
| 连播 / 弹幕 / 清屏 / 全屏 / 网页全屏 | `K` / `B` / `J` / `H` / `Y` |
| 调大 / 调小音量 | `Shift` + `+` / `Shift` + `-` |
| 查看全部快捷键 | `?` |
| 关闭弹窗 / 退出大图预览或全屏 / 返回上一页 | `Esc` |
| 评论原图查看器切换上一张 / 下一张 | `←` / `→` |
| 评论原图放大 / 缩小 / 还原比例 | `+` / `-` / `0` |

## 从源码运行与构建

构建 MyDouyin 需要 **Go 1.27.3** 或更新版本，仓库通过 `go tool mygo` 调用内置 MyGo 工具链。

```sh
# 开发模式直接运行与跑全量测试
go run .
go test ./...
```

- **macOS 构建跨平台发布包（默认同时输出 `darwin/arm64`、`darwin/amd64`、`windows/amd64`、`windows/arm64` 与 `linux/amd64`）**：运行 `./scripts/build-release.sh`。脚本从干净 Git 快照构建，`build.noindex/release-*` 默认仅保留最新 1 份，上传后可执行 `./scripts/build-release.sh --prune-only --keep 0` 释放磁盘空间。
- **一键双发到 Cloudflare R2 更新源与 GitHub Releases**：运行 `./scripts/publish-release.sh`（复用本机 `wrangler` 与 `gh`，自动先传大文件再传 `no-cache` 清单；如需只发 R2 可加 `--r2-only`）。
- **Windows 本地构建（PowerShell 7）**：运行 `./scripts/build-windows.ps1`（默认按本机架构自动选择 `amd64` 或 `arm64`，也可传 `-Arch amd64`、`-Arch arm64` 或 `-Arch all`），同样自动清理旧产物并仅保留最新 1 份。

### Linux（社区实验性适配）从源码编译与运行

> [!NOTE]
> 当前 `linux` 分支提供原生 Linux 实验性适配：界面由 MyGo（OpenGL）绘制，视频播放走系统 **GStreamer**（自动启用 VA-API / NVDEC 硬件解码），抖音 / TikTok 等内嵌登录与签名页走系统 **WebKitGTK**（无需 Wine / Proton，也不需要 CGo 编译依赖）。

1. **安装构建与运行时依赖**（需要 **Go 1.27.3+**）：

```sh
# Arch Linux / CachyOS
sudo pacman -S --needed go gtk3 webkit2gtk-4.1 gstreamer gst-plugins-base gst-plugins-good gst-plugins-bad gst-plugins-ugly gst-libav

# Debian / Ubuntu（需自行确保 Go >= 1.27.3）
sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0 gstreamer1.0-plugins-base gstreamer1.0-plugins-good gstreamer1.0-plugins-bad gstreamer1.0-plugins-ugly gstreamer1.0-libav
```

2. **编译并运行**：

```sh
go build -o ./mydouyin-linux .
./mydouyin-linux
```

3. **硬件解码与老旧机型说明**：
   - 启动时会自动探测本机 GStreamer 注册的 VA-API / NVDEC 硬件解码器（`vah265dec` / `vaav1dec` / `nvh265dec` / `nvav1dec`）。
   - 在不支持 HEVC / AV1 硬解的老机型（如仅支持 H.264 硬解的老 Intel 核显）上会自动优先请求 H.264 流；也可以通过环境变量手动强制：

```sh
MYDOUYIN_PREFER_H264=1 ./mydouyin-linux
```

## 常见问题（FAQ）

### 红果短剧有电脑版吗？如何在 Mac 和 Windows 上不用安卓模拟器看红果短剧？

MyDouyin 内置了完整的 **MyHongguo 红果短剧模式**，原生运行在 macOS（Apple Silicon / Intel）和 Windows 10/11（x64 / ARM64）上，不需要安装安卓模拟器或手机投屏。打开软件后点击左上角品牌胶囊或按 `⌘2` / `Ctrl+2` 即可进入红果短剧模式，支持双星引力场、发现、榜单、分类、上新、搜索、剧集详情、弹幕、评论与断点续播。

### 如何让所有视频默认以 2 倍速播放？

打开「设置 → 播放 → 全局倍速」，选择 `2x`，切换视频、切集、切换模式及重启应用后都会保留；播放器下方的倍速菜单也会同步修改这一设置。直播保持原速。选择 `1x` 可恢复正常速度。

### 不登录账号可以直接使用吗？

可以。**MyHongguo** 全程免登录匿名运行，追剧收藏和断点进度保存在本机；**MyTV** 没有账号体系，只需添加片源，个别网盘片源需要扫码登录对应网盘；**MyFanqie** 免登录即可直读免费章节并使用本地书架、书签、离线缓存与听书朗读（仅回退读取、已购 / SVIP 内容或内置 `fanqie` 书源云端书架同步时需要可选网页登录）；**MyDouyin**、**MyBili**、**MyYouTube** 与 **MyRenren** 均支持免登录直接浏览公开推荐、分区、搜索、作者/频道主页并播放公开剧集或视频；仅在同步个人推荐、订阅动态、评论互动、点赞收藏、B 站 AI 字幕或人人视频高清画质与云端历史收藏时需要分别登录。

### Windows 上使用需要额外安装 FFmpeg、yt-dlp 或微软商店 HEIC/HEVC 扩展吗？

不需要 FFmpeg、yt-dlp 和 HEIC 扩展。Windows 版视频直接由系统自带的 Media Foundation 硬件解码，不附带 FFmpeg，YouTube 采用内置纯 Go SABR 解析也无需 Node/Deno/yt-dlp；红果短剧的签名 HEIC 封面由内置纯 Go `h265/heic` 解码器直接解码并转为本地 JPEG 缓存。

红果短剧的视频全部是 HEVC(H.265)，需要微软的 HEVC 视频扩展。没装的话，播放时点「一键安装」，会直接从微软的下载服务器取免费的「HEVC Video Extensions from Device Manufacturer」，校验后装上，装好自动接着播，一般几秒钟。这一步不经过微软商店，关了 Windows 更新、精简版系统或商店被禁用的电脑也能装；只有连不上微软服务器时才退回商店安装。请不要从第三方网站下载付费版的安装包，它们过不了授权校验（错误 0xc00db3b3）；已经装了的，播放时点「一键修复」，会卸掉它换装免费版。

仅 Windows N / KN 精简版需要先安装系统可选功能 Media Feature Pack。

### Windows 红果装好 HEVC 扩展后仍报 `0xc00d36b4`，怎样取诊断？

播放一集直到报错，打开「设置 → 更新」，点「诊断信息」一行的「复制」，粘贴到 issue 即可。里面有应用版本、系统、显卡和驱动版本，以及这次失败的 `MF playback failure:` 一行。

需要更细的播放过程记录时，完全退出 MyDouyin，在 `MyDouyin.exe` 所在目录打开 PowerShell，运行：

```powershell
$env:MYDOUYIN_VIDEO_DIAG = '1'
.\MyDouyin.exe
```

播放一集直到报错，再运行下面的命令。按时间确认是刚才的失败，把这一行、应用版本和显卡型号发到 issue 即可。

```powershell
Select-String -Path "$env:TEMP\mydouyin-video-diag.log" -Pattern 'MF playback failure:' | Select-Object -Last 1 -ExpandProperty Line
```

`size` 是 MP4 视频条目里的宽高，`general_level_idc=186->153 rewrite=true` 表示代理把声明的 Level 从 6.2 降到了 5.1。`rewrite=false` 表示检查过但没有改写，`unobserved` 表示这条播放路径没有相应的观测值。

如需区分解码器输入是 `MFVideoFormat_HEVC` 还是 `MFVideoFormat_HEVC_ES`，需要在出错的 Windows 上跟踪协商。应用将地址交给 `IMFMediaEngine`，它的错误通知只给出错误类别和 HRESULT。安装了 Windows SDK 的机器可在 MyDouyin 已打开、尚未点播时，在另一 PowerShell 窗口运行以下命令。复现一次后退出 MyDouyin。

```powershell
$mftrace = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\*\x64\mftrace.exe" | Sort-Object FullName -Descending | Select-Object -First 1
& $mftrace.FullName -a MyDouyin.exe -o "$env:TEMP\mydouyin-mftrace.txt"
Select-String -Path "$env:TEMP\mydouyin-mftrace.txt" -Pattern 'SetInputType|c00d36b4' -Context 1,1
```

在视频解码器的 `SetInputType` 调用中查看 `MF_MT_SUBTYPE` 和返回码。HEVC 的 GUID 以 `43564548` 开头，HEVC_ES 以 `53564548` 开头。协商可能会尝试多个类型，也可能在设置输入前失败。反馈时只需摘录 subtype、返回码和调用顺序，完整跟踪可能含播放地址。[微软 MFTrace 使用说明](https://learn.microsoft.com/windows/win32/medfound/using-mftrace)

### Mac 长时间刷视频会把缓存写满硬盘吗？

不会。MyDouyin 在 macOS 上对 AVFoundation 显式启用 `AVURLAssetUsesNoPersistentCacheKey`，只保留少量内存预读，不会把整段 MP4 写入 `$TMPDIR/MediaCache`；本地封面缓存也带自动数量上限与清理策略。

### 红果短剧遇到地区限制、代理异常或风控加载不出来怎么办？

点击右上角齿轮打开「设置」，在「红果短剧 (MyHongguo)」分区确认「绕过系统代理直连」处于开启状态（默认开启）。如果匿名设备触发限流，点击「重置匿名设备」即可重新生成匿名身份；进阶用户也可以在该分区填写自定义的远端签名服务地址与 Token。

### MyTikTok 和 MyYouTube 如何配置代理？会影响抖音、红果、B 站、人人视频或番茄小说吗？

不会影响。进入 **MyTikTok**（`⌘3` / `Ctrl+3`）或 **MyYouTube**（`⌘5` / `Ctrl+5`）后，海外请求、媒体拉流与字幕翻译默认自动识别系统代理（macOS 读网络代理设置、Windows 读 Internet 选项，代理开关会在 5 秒内自动跟进）。如需单独指定，可在「设置 → 海外网络代理（TikTok / YouTube 共用）」填写 `http://` 或 `socks5://` 代理地址。该代理**只给 TikTok、YouTube 与 MyTV 使用**，抖音、红果短剧、B 站、人人视频与番茄小说仍按直连链路访问。

MyTV 用这个代理访问订阅和站点接口；视频流先直连，国内 CDN 不会因为走了海外代理被拒，直连失败才改走代理并记住该域名 30 分钟。局域网、`.local` 与 Tailscale（`100.64.0.0/10`）地址始终直连，NAS 上的网盘不受代理影响。

MyTV 的海外代理留空时，订阅和站点接口保持直连；只有 TMDB（片单与海报）会自动跟随系统代理，不用再手动填写也能通过 TMDB 密钥测试。

如果用 Clash 一类的分流工具，请把字节跳动的域名整个设为直连，不要只直连 `GEOSITE,douyin`。抖音的验证码和登录页会用到 `zijieapi.com`、`bytedance.com`、`byteimg.com` 等公共域名，这些域名走海外节点时，同一个会话会同时出现国内和海外 IP，验证码会报「网络环境较差 [5014]」。推荐的规则顺序是 `GEOSITE,tiktok,PROXY` → `GEOSITE,bytedance,DIRECT` → `GEOSITE,cn,DIRECT`。`bytedance` 列表里也包含 tiktok.com，所以 tiktok 那条要放在前面。

### MyTV 自带片源吗？alist-tvbox 的 PG 订阅能用吗？

MyTV 不自带任何片源。进入 MyTV 后打开「片源管理」，添加 TVBox 订阅、OpenList / WebDAV 网盘或 M3U / TXT 直播源即可使用。

推荐用 alist-tvbox 后台「系统配置 → T4 接口」里的 `/t4/{token}` 地址，不用装引擎，阿里、夸克、115 网盘和插件源都能通过它播放。PG 订阅（`/sub/pg`）和其他订阅里的安卓 JAR / 脚本站点（type 3）也能用，要先在「设置 → MyTV」一键安装安卓源引擎；个别站点的爬虫在电脑上可能跑不起来，换一个站即可。

### macOS 首次打开提示“无法验证开发者”或“已损坏”怎么办？

MyDouyin 尚未进行 Apple 官方公证，macOS Gatekeeper 会默认拦截首次运行。将应用拖入 `/Applications` 后，前往「系统设置 › 隐私与安全性」点击「仍要打开」，或在终端运行 `xattr -dr com.apple.quarantine /Applications/MyDouyin.app` 即可启动。

### 十种模式的登录凭证、追剧与阅读/收听记录和个人设置保存在哪里？

所有个人数据只保存在本机标准应用配置目录中（macOS 位于 `~/Library/Application Support/Douyin`、`~/Library/Application Support/TikTok` 与 `~/Library/Application Support/mydouyin`，Windows 位于 `%APPDATA%` 对应目录）。其中 B 站登录会话存于 `bilibili-session.json`，YouTube OAuth 会话存于 `youtube-session.json`，人人视频会话存于 `renren-session.json`（`0600` 权限），聚合直播订阅与虎牙/斗鱼会话存于 `live-follows.json`、`huya-cookies.json` 与 `douyu-cookies.json`，喜马拉雅本地订阅、收听历史与会话存于 `Douyin/ximalaya/`，跨平台历史存于 `hub.json`。MyTV 的片源、收藏与观看记录存于 `Douyin/tvbox/` 目录下的 `tvbox-state.json`、`tvbox-favorites.json` 与 `tvbox-history.json`，安卓源引擎默认装在 `Douyin/tvbox/engine`。MyFanqie 的本地书架、阅读进度与书签存于 `Douyin/fanqie/fanqie-shelf.json`，自定义书源存于 `Douyin/fanqie/fanqie-sources.json`（`0600` 权限），章节 / 目录 / 字体缓存与听书音频缓存分别位于 `Douyin/fanqie/cache/`（默认 100 MiB）与 `Douyin/fanqie/tts-cache/`（默认 200 MiB）；可选网页账号凭证、Sidecar Token 与 OpenAI 兼容 TTS API Key 均存于系统钥匙串，不写入 `settings.json`。覆盖安装或应用内热更新均会保留登录态、偏好设置与观看 / 阅读 / 收听进度。

## 反馈问题与贡献代码

提 issue 请用[问题反馈或功能建议表单](https://github.com/margbug01/MyDouyin/issues/new/choose)，一个 issue 只写一件事。提 PR 前请读 [CONTRIBUTING.md](CONTRIBUTING.md)：用 AI Agent 分析或修改本仓库时，需要先安装 [pstack](https://github.com/backnotprop/pstack) 并加载 poteto-mode。

## 致谢

MyDouyin 的实现借鉴并受益于以下优秀开源项目与社区贡献者的工作，特此致谢：

- **[MyGo](https://github.com/egoist/mygo)**：提供轻量原生的 Go 跨平台 GUI、系统原生视频播放与签名增量更新框架，构成了本项目的基础底座。
- **[openhongguo](https://github.com/beilunyang/openhongguo)**（及上游修复贡献者 **[J3n5en/openhongguo](https://github.com/J3n5en/openhongguo)**）：开源红果短剧协议分析与 Go SDK，为 MyHongguo 红果短剧模式提供了核心支持。
- **[purego](https://github.com/ebitengine/purego)**：让 Go 程序无需 CGo 即可直接调用系统原生动态库。
- **[gen2brain/h265](https://github.com/gen2brain/h265)**：纯 Go HEVC / HEIC 图像解码实现，使 Windows 端无需微软商店扩展即可直接显示红果短剧封面。
- **[FongMi/TV](https://github.com/FongMi/TV)**：TVBox 生态的开源安卓客户端，MyTV 的订阅解密与 T4 接口调用方式与它保持兼容。
- **[alist-tvbox](https://github.com/power721/alist-tvbox)**：把网盘与插件源统一成 T4 接口的开源服务，是 MyTV 对接阿里、夸克与 115 网盘的推荐方式。
- **[xiugou-tv](https://github.com/qfw66/xiugou-tv)**：可选安卓源引擎的上游（GPL-3.0），以独立进程运行 type 3 站点，不打包进 MyDouyin。

## 友链

- **[LINUX DO](https://linux.do)**：真诚、友善、团结、专业的开源与技术交流社区（新的理想型社区）。

## 开源许可

本项目基于 [Apache License 2.0](LICENSE) 开源。
