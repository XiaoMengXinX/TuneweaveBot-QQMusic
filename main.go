// Command qqmusic 是 TuneweaveBot 的 QQ 音乐 WASM 插件。
package main

import (
	"net/http"

	"github.com/XiaoMengXinX/TuneweaveBot/pluginsdk"
)

const pluginVersion = "1.1.1"
const providerName = "qqmusic"
const displayName = "QQ音乐"
const defaultQuality = "hires"
const defaultAutoRenew = true

var (
	commitSHA, buildTime, updateURL, versionURL string
	client                                      *http.Client
	cfg                                         struct {
		Cookie    string `json:"cookie"`
		Quality   string `json:"quality"`
		AutoRenew bool   `json:"auto_renew"`
	}
)

type provider struct{}
type authenticator struct{}

func init() {
	pluginsdk.Register(pluginsdk.Plugin{
		Manifest: pluginsdk.Manifest{
			Name: providerName, DisplayName: displayName, Code: "qq",
			Version: pluginVersion, Commit: commitSHA, BuildTime: buildTime,
			UpdateURL: updateURL, VersionURL: versionURL,
			DefaultTagFormat: pluginsdk.TagFormatID3,
			Commands:         []pluginsdk.Command{{Name: "qqmusic", Description: "使用 QQ 音乐点歌"}},
			LinkHosts:        []string{"y.qq.com", "url.cn"},
			HTTPAllowedHosts: []string{"y.qq.com", "*.y.qq.com", "ssl.ptlogin2.qq.com", "ssl.ptlogin2.graph.qq.com", "graph.qq.com", "url.cn"},
			ConfigSchema: []pluginsdk.ConfigField{
				{Key: "cookie", Type: "string", Secret: true, Default: "", Comment: "QQ 音乐 Cookie，也可用 /login qqmusic 扫码登录"},
				{Key: "auto_renew", Type: "bool", Default: defaultAutoRenew, Comment: "登录检测时自动续期QQ音乐凭据"},
				{Key: "quality", Type: "string", Default: defaultQuality, Comment: "优先音质：hires/lossless/high/standard"},
			},
		},
		Init: initPlugin, Provider: provider{}, Auth: authenticator{},
	})
}

func main() {}

func initPlugin(c *pluginsdk.Context, credential string) error {
	client = pluginsdk.NewHTTPClient()
	cfg.Quality = defaultQuality
	cfg.AutoRenew = defaultAutoRenew
	if err := c.Config(&cfg); err != nil {
		return err
	}
	if credential != "" {
		cfg.Cookie = credential
	}
	_, err := cookieLoad(c)
	return err
}

func (authenticator) Begin(c *pluginsdk.Context, mode string) (*pluginsdk.AuthChallenge, error) {
	if mode == "token" {
		return &pluginsdk.AuthChallenge{Type: pluginsdk.AuthToken, Key: "cookie", Content: "请回复本条消息，发送 QQ 音乐 Cookie（含 uin 和 qqmusic_key 或 qm_keyst）"}, nil
	}
	return beginQR(c)
}

func loginSuccess(cookie, nickname string) *pluginsdk.AuthState {
	return &pluginsdk.AuthState{State: pluginsdk.AuthSuccess, Credential: cookie, Nickname: nickname,
		Persist: &pluginsdk.Persist{Section: providerName, Key: "cookie"}}
}

func (authenticator) Apply(c *pluginsdk.Context, credential string) error {
	return cookieSave(c, credential)
}
