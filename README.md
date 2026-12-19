# TuneweaveBot QQ音乐插件

独立的Go WASM插件，使用TuneweaveBot的pluginsdk ABI v2。插件名为 `qqmusic`，短代码为 `qq`。

## 安装

使用支持ABI v2的TuneweaveBot。可在管理面板的插件页填入以下地址安装，也可以将压缩包放进宿主的插件目录并重载Bot。

```text
https://github.com/XiaoMengXinX/TuneweaveBot-QQMusic/releases/latest/download/qqmusic.wasm.gz
```

发布版通过同一目录下的 `version.json` 检查更新。需要回退时，从[历史版本](https://github.com/XiaoMengXinX/TuneweaveBot-QQMusic/releases)下载指定版本的压缩包。

## 本地构建

使用Go 1.26或更高版本。将本仓库和 `TuneweaveBot` 放在同一目录下，Go通过 `../TuneweaveBot/pluginsdk` 引用支持ABI v2的SDK。在本仓库根目录执行

```sh
go test ./...
./build.sh
mkdir -p ../TuneweaveBot/dist/plugins
cp dist/qqmusic.wasm.gz ../TuneweaveBot/dist/plugins/
```

以上命令假设宿主的 `[plugins] dir` 为 `dist/plugins`。如已配置其他目录，把压缩包复制到该目录，然后重载Bot。宿主也能直接加载 `dist/qqmusic.wasm`，同一目录内只放一种格式。

构建脚本生成 `dist/version.json`，其中包含版本、构建时间、commit和压缩包的SHA-256。本地构建默认关闭在线更新，可用 `RELEASE_URL` 指定压缩包和版本文件所在的URL目录。

## 发布

GitHub Actions从 `XiaoMengXinX/TuneweaveBot` 检出 `pluginsdk`，默认使用 `master`。如需指定SDK版本，可将本仓库的Actions变量 `TUNEWEAVEBOT_REF` 设为公开可访问且包含兼容SDK的分支、标签或commit。手动运行Plugin工作流可测试并下载构建产物。

发布稳定版时，更新 `main.go` 中的 `pluginVersion` 并提交，再推送对应的 `vX.Y.Z` 标签。例如 `1.0.0` 对应 `v1.0.0`。工作流校验版本号和压缩包校验和后创建独立的GitHub Release。最高稳定版本作为Latest，补发旧版本时保留原来的更新入口。

## 使用

| 命令 | 用途 |
| --- | --- |
| `/qqmusic 关键词` | 搜索并播放第一首歌曲 |
| `/qqmusic 0039MnYb0qxYhV` | 按MID点歌，也支持数字ID和QQ音乐单曲链接 |
| `/search qq 关键词` | 查看搜索结果 |
| `/lyric qq 0039MnYb0qxYhV` | 获取歌词 |
| `/login qq` | 用手机QQ扫描二维码，2分钟内确认 |
| `/login qq token` | 提交QQ音乐Cookie |

## 配置与登录

在宿主配置文件中设置

```toml
[plugins.qqmusic]
enabled = true
cookie = ""
quality = "hires"
auto_renew = false
```

访客可以搜索和播放平台开放的歌曲。管理员可在Bot私聊或面板登录。手动提交的Cookie需包含 `uin` 和 `qqmusic_key` 或 `qm_keyst`。请妥善保管宿主配置文件和数据库。

`quality` 默认为 `hires`。插件从所选音质开始，按 `hires`、`lossless`、`high`、`standard` 的顺序逐档尝试。已有配置中的 `quality` 会保留，想优先播放Hi-Res时请将它设为 `hires`。

启用 `auto_renew` 后，插件在定时检查登录状态时尝试续期。续期需要完整的QQ授权信息和凭据创建时间，更新后的凭据保存在宿主插件KV中。

## 来源与许可

本插件移植自[liuran001/MusicBot-Go的QQ音乐插件](https://github.com/liuran001/MusicBot-Go/tree/05df3b4755595b52a07d4e4b4a99af12dae51718/plugins/qqmusic)，原作者及贡献者见[上游项目](https://github.com/liuran001/MusicBot-Go)。2026年12月19日移植时，按TuneweaveBot的pluginsdk改写了插件注册、链接匹配、接口请求、登录和音频交付。扫码流程参考[QQMusicApi](https://github.com/L-1124/QQMusicApi/blob/main/qqmusic_api/modules/login.py)和[QQMusicApi-rs](https://github.com/jinzhongjia/QQMusicApi-rs/blob/main/crates/qqmusic-api/src/modules/login.rs)。项目沿用[GPL-3.0](LICENSE)。
