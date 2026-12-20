# TuneweaveBot QQ音乐插件

独立的Go WASM插件，使用TuneweaveBot的pluginsdk ABI v2。插件名为 `qqmusic`，短代码为 `qq`。

## 安装与更新

使用支持ABI v2的[TuneweaveBot](https://github.com/XiaoMengXinX/TuneweaveBot/releases)。在管理面板的插件页粘贴以下地址。安装成功后，Bot会等待当前任务完成并自动重载。

```text
https://github.com/XiaoMengXinX/TuneweaveBot-QQMusic/releases/latest/download/qqmusic.wasm.gz
```

发布版通过[version.json](https://github.com/XiaoMengXinX/TuneweaveBot-QQMusic/releases/latest/download/version.json)检查更新。管理员可在面板中更新，也可以在私聊中发送 `/checkupdate`。需要回退时，从[历史版本](https://github.com/XiaoMengXinX/TuneweaveBot-QQMusic/releases)下载对应的压缩包。

## 构建与测试

使用Go 1.27.5或更高版本。在插件仓库根目录执行 `./build.sh --check` 运行检查、测试并构建，直接执行 `./build.sh` 只构建。

独立构建和CI需要Git和上游仓库的网络访问权限。脚本直接从上游解析一次 `pluginsdk@latest`，在临时模块文件中锁定测试和打包所用的版本，保留仓库中的 `go.mod` 和 `go.sum`。同一标签再次构建时可能选中更新的SDK，可在 `dist/version.json` 的 `sdk` 字段查看实际版本。

使用本地SDK联调时，在尚无 `go.work` 的插件目录执行 `go work init . ../TuneweaveBot/pluginsdk`。脚本沿用当前工作区，本地SDK的版本标为 `workspace`。执行 `GOWORK=off ./build.sh --check` 可按CI的方式独立构建。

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
| `/login qq` | 扫码登录（推荐） |
| `/login qq token` | 提交QQ音乐Cookie |

## 配置与登录

在宿主配置文件中设置

```toml
[plugins.qqmusic]
enabled = true
quality = "hires"
auto_renew = true
```

访客可以搜索和播放平台开放的歌曲。需要登录时，推荐管理员私聊发送 `/login qq` 或在管理面板选择扫码登录，用手机QQ扫描二维码并在2分钟内确认。

也可私聊发送 `/login qq token`，用QQ音乐Cookie回复Bot的提示消息。Cookie需包含 `uin`，以及 `qqmusic_key` 或 `qm_keyst` 中的至少一项。

`quality` 默认为 `hires`。插件从所选音质开始，按 `hires`、`lossless`、`high`、`standard` 的顺序逐档尝试。已有配置中的 `quality` 会保留，想优先播放Hi-Res时请将它设为 `hires`。

从TuneweaveBot `v1.0.0-beta.15` 起，登录和续期只更新SQLite中的插件KV。宿主仅在数据库缺少主凭据键时导入旧配置的 `cookie`。管理员可私聊发送 `/logout qq` 清除共享会话。退出后，重启Bot会继续使用访客身份。

`auto_renew` 默认开启。升级时保留已有的 `auto_renew = false`，需要续期时请改为 `true` 或删除该行并重载。

宿主默认在启动时及每30分钟检查登录状态。插件根据 `psrf_musickey_createtime` 判断续期时间。凭据创建超过20小时且未满24小时，插件会携带现有授权字段尝试续期。部分字段缺失时能否续期由QQ音乐决定。缺少创建时间时只检查登录状态。

新凭据通过登录验证后，插件才会替换原凭据。续期失败时，插件继续检查原会话。原会话失效后，公开歌曲仍可通过访客模式播放。

只想关闭登录失效提醒时，在 `/plugin` 或面板中关闭提醒（`auth_notify = false`），保留登录检测（`auth_check = true`）。关闭检测会暂停定时续期。

## 来源与许可

本插件移植自[liuran001/MusicBot-Go的QQ音乐插件](https://github.com/liuran001/MusicBot-Go/tree/05df3b4755595b52a07d4e4b4a99af12dae51718/plugins/qqmusic)，原作者及贡献者见[上游项目](https://github.com/liuran001/MusicBot-Go)。2026年12月19日移植时，按TuneweaveBot的pluginsdk改写了插件注册、链接匹配、接口请求、登录和音频交付。扫码流程参考[QQMusicApi](https://github.com/L-1124/QQMusicApi/blob/main/qqmusic_api/modules/login.py)和[QQMusicApi-rs](https://github.com/jinzhongjia/QQMusicApi-rs/blob/main/crates/qqmusic-api/src/modules/login.rs)。项目沿用[GPL-3.0](LICENSE)。
