# TuneweaveBot QQ音乐插件

独立的Go WASM插件，使用TuneweaveBot的pluginsdk ABI v2。插件名为 `qqmusic`，短代码为 `qq`。

## 构建与安装

使用Go 1.26或更高版本。将本仓库和 `TuneweaveBot` 放在同一目录下，Go通过 `../TuneweaveBot/pluginsdk` 引用宿主的SDK。在本仓库根目录执行

```sh
go test ./...
./build.sh
mkdir -p ../TuneweaveBot/dist/plugins
cp dist/qqmusic.wasm.gz ../TuneweaveBot/dist/plugins/
```

以上命令假设宿主的 `[plugins] dir` 为 `dist/plugins`。如已配置其他目录，把压缩包复制到该目录，然后重载Bot。宿主也能直接加载 `dist/qqmusic.wasm`，同一目录内只放一种格式。

构建脚本生成 `dist/version.json`，其中包含版本、构建时间、commit和压缩包的SHA-256。发布时设置 `RELEASE_URL` 为压缩包和版本文件所在的URL目录，宿主即可检查更新。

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
quality = "high"
auto_renew = false
```

访客可以搜索和播放平台开放的歌曲。管理员可在Bot私聊或面板登录。手动提交的Cookie需包含 `uin` 和 `qqmusic_key` 或 `qm_keyst`。请妥善保管宿主配置文件和数据库。

`quality` 可选 `hires`、`lossless`、`high` 和 `standard`。插件从所选音质开始，按账号权限和平台返回的可用音源逐档降低。

启用 `auto_renew` 后，插件在定时检查登录状态时尝试续期。续期需要完整的QQ授权信息和凭据创建时间，更新后的凭据保存在宿主插件KV中。

## 来源与许可

本插件移植自[liuran001/MusicBot-Go的QQ音乐插件](https://github.com/liuran001/MusicBot-Go/tree/05df3b4755595b52a07d4e4b4a99af12dae51718/plugins/qqmusic)，原作者及贡献者见[上游项目](https://github.com/liuran001/MusicBot-Go)。2026年12月19日移植时，按TuneweaveBot的pluginsdk改写了插件注册、链接匹配、接口请求、登录和音频交付。扫码流程参考[QQMusicApi](https://github.com/L-1124/QQMusicApi/blob/main/qqmusic_api/modules/login.py)和[QQMusicApi-rs](https://github.com/jinzhongjia/QQMusicApi-rs/blob/main/crates/qqmusic-api/src/modules/login.rs)。项目沿用[GPL-3.0](LICENSE)。
