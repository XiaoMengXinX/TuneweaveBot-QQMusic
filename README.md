# TuneweaveBot QQ音乐插件

独立的Go WASM插件，使用TuneweaveBot的pluginsdk ABI v2。插件名为 `qqmusic`，短代码为 `qq`。

## 安装与更新

使用支持ABI v2的[TuneweaveBot](https://github.com/XiaoMengXinX/TuneweaveBot/releases/tag/v1.0.0-beta.11)。在管理面板的插件页粘贴以下地址安装，然后重载插件。

```text
https://github.com/XiaoMengXinX/TuneweaveBot-QQMusic/releases/latest/download/qqmusic.wasm.gz
```

发布版通过[version.json](https://github.com/XiaoMengXinX/TuneweaveBot-QQMusic/releases/latest/download/version.json)检查更新。管理员可在面板中更新，也可以在私聊中发送 `/checkupdate`。需要回退时，从[历史版本](https://github.com/XiaoMengXinX/TuneweaveBot-QQMusic/releases)下载对应的压缩包。

## 构建与测试

使用Go 1.26或更高版本。在插件仓库根目录执行 `./build.sh --check` 运行检查、测试并构建，直接执行 `./build.sh` 只构建。

独立构建和CI通过 `pluginsdk@latest` 选择SDK，在临时模块文件中锁定本次构建的依赖，保留仓库中的 `go.mod` 和 `go.sum`。`version.json` 的 `sdk` 字段记录实际版本。使用本地SDK联调时，在尚无 `go.work` 的插件目录执行 `go work init . ../TuneweaveBot/pluginsdk`，再按上述命令构建。设置 `GOWORK=off` 可切回独立构建。

脚本生成 `dist/qqmusic.wasm`、`dist/qqmusic.wasm.gz` 和 `dist/version.json`。将压缩包复制到宿主配置的 `[plugins] dir` 目录后重载插件。同一目录内只保留一种格式。

`version.json` 记录版本号、构建时间、commit和压缩包的SHA-256。本地构建默认关闭在线更新。自行托管时，可将 `RELEASE_URL` 设为压缩包和版本文件所在目录的URL。

## 发布

向 `main` 推送代码、向该分支提交PR或手动运行Plugin工作流时，GitHub Actions会运行检查和测试，并上传可供下载的构建产物。

发布稳定版时，更新并提交 `main.go` 中的 `pluginVersion`，再推送对应的 `vX.Y.Z` 标签。只有标签推送会触发发布。工作流将Latest更新地址写入插件，核对版本号、commit和压缩包的SHA-256后创建Release。补发旧版时，Latest仍指向最高稳定版本。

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
