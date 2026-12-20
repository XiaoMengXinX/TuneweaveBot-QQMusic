# TuneweaveBot QQ音乐插件

访客可以搜索和播放公开歌曲。登录后，可用曲目和音质取决于账号权限。

## 安装

在 [TuneweaveBot](https://github.com/XiaoMengXinX/TuneweaveBot) 管理面板的插件页粘贴以下地址：

```text
https://github.com/XiaoMengXinX/TuneweaveBot-QQMusic/releases/latest/download/qqmusic.wasm.gz
```

也可从 [Releases](https://github.com/XiaoMengXinX/TuneweaveBot-QQMusic/releases) 下载压缩包，放入 `plugins/` 后发送 `/reload`。管理员可用 `/checkupdate` 检查更新。

## 使用

直接发送QQ音乐单曲链接，或用 `/qqmusic` 加歌名、MID或数字ID点歌。用 `/search qq 雑踏、僕らの街` 搜索，用 `/lyric qq 聿日箋秋` 获取歌词。

**推荐扫码登录。** 管理员私聊发送 `/login qq`，用手机QQ扫码并在2分钟内确认。发送 `/logout qq` 可退出共享账号。

也可发送 `/login qq token`，用QQ音乐Cookie回复登录提示。Cookie需包含 `uin`，以及 `qqmusic_key`、`qm_keyst` 中的至少一项。

## 音质与续期

```toml
[plugins.qqmusic]
quality = "hires"
auto_renew = true
```

音质从所选档位开始，按 `hires`、`lossless`、`high`、`standard` 逐档尝试。

默认开启自动续期。请保留登录检查，关闭检查也会暂停续期。修改配置后发送 `/reload`。会话失效后请重新扫码。

## 来源与许可

移植自 [liuran001/MusicBot-Go](https://github.com/liuran001/MusicBot-Go/tree/05df3b4755595b52a07d4e4b4a99af12dae51718/plugins/qqmusic)，扫码登录参考 [QQMusicApi](https://github.com/L-1124/QQMusicApi/blob/main/qqmusic_api/modules/login.py) 和 [QQMusicApi-rs](https://github.com/jinzhongjia/QQMusicApi-rs/blob/main/crates/qqmusic-api/src/modules/login.rs)。沿用 [GPL-3.0](LICENSE)。
