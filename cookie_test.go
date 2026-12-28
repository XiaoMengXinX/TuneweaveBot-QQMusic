package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/XiaoMengXinX/TuneweaveBot/pluginsdk"
	"github.com/XiaoMengXinX/TuneweaveBot/pluginsdk/plugintest"
)

const (
	cookieTestValid   = `{"code":0,"req1":{"code":0,"data":{"info":{"retCode":0,"nick":"private"}}}}`
	cookieTestExpired = `{"code":0,"req1":{"code":1000}}`
)

type cookieTransport func(*http.Request) (*http.Response, error)

func (f cookieTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func cookieTestHost(t *testing.T) *plugintest.Host {
	t.Helper()
	oldClient, oldCfg := client, cfg
	t.Cleanup(func() { client, cfg = oldClient, oldCfg })
	host := plugintest.New(t)
	client = pluginsdk.NewHTTPClient()
	cfg.Cookie, cfg.AutoRenew = "", false
	return host
}

func cookieResponse(body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}
}

func TestCookieParsing(t *testing.T) {
	for _, tt := range []struct{ raw, uin, key string }{
		{"", "0", ""},
		{"uin = o00123; qm_keyst = fallback==", "123", "fallback=="},
		{"uin=O0004; qm_keyst=other; qqmusic_key=primary", "4", "primary"},
		{"uin=bad; qqmusic_key=; qm_keyst=secondary", "0", "secondary"},
		{"otheruin=123; other_qqmusic_key=ignored", "0", ""},
	} {
		if uin, key := parseQQAuth(tt.raw); uin != tt.uin || key != tt.key {
			t.Error("unexpected QQ authentication fields")
		}
	}
}

func TestCookieAnonymousAndInvalidInput(t *testing.T) {
	host := cookieTestHost(t)
	host.Transport = cookieTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected HTTP request")
		return nil, nil
	})
	c := &pluginsdk.Context{}
	auth := authenticator{}
	if status, err := auth.Status(c); err != nil || status.Authenticated || status.Account != "" {
		t.Fatal("anonymous access should report no login")
	}
	for _, invalid := range []string{"", "uin=42", "uin=bad; qm_keyst=x", "uin=42; qm_keyst=x\r\nX-Foo: y"} {
		state, err := auth.Submit(c, "cookie", invalid)
		if err != nil || state.State != pluginsdk.AuthExpired {
			t.Error("invalid input accepted")
		}
	}
}

func TestCookieSubmitAndStatus(t *testing.T) {
	host := cookieTestHost(t)
	c := &pluginsdk.Context{}
	auth := authenticator{}
	cfg.Cookie = "uin=42; qm_keyst=old"
	const raw = "uin=o00042; qm_keyst=new==; extra=private"
	host.Transport = cookieTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodPost || r.URL.String() != "https://u.y.qq.com/cgi-bin/musicu.fcg" || r.Header.Get("Cookie") != "" {
			t.Fatal("unexpected credential destination")
		}
		var request struct {
			Comm struct{ Uin, Authst string }
			Req1 struct{ Module, Method string }
		}
		if json.NewDecoder(r.Body).Decode(&request) != nil || request.Comm.Uin != "42" ||
			request.Req1.Module != "music.UserInfo.userInfoServer" || request.Req1.Method != "GetLoginUserInfo" {
			t.Fatal("unexpected login check")
		}
		if request.Comm.Authst == "new==" {
			return cookieResponse(cookieTestValid), nil
		}
		return cookieResponse(cookieTestExpired), nil
	})
	if status, err := auth.Status(c); err != nil || status.Authenticated {
		t.Fatal("invalid login reported available")
	}
	state, err := auth.Submit(c, "cookie", cfg.Cookie)
	if err != nil || state.State != pluginsdk.AuthExpired {
		t.Fatal("rejected submission should expire")
	}
	state, err = auth.Submit(c, "cookie", "Cookie: "+raw)
	if err != nil || state.State != pluginsdk.AuthSuccess || state.Credential != raw ||
		state.Persist == nil || state.Persist.Key != "cookie" || state.Nickname != "" {
		t.Fatal("unexpected successful submission")
	}
	if host.KV["cookie"] != nil || parseCookieValue(cfg.Cookie, "qm_keyst") != "old" {
		t.Fatal("submission changed the active credential before apply")
	}
	if err := auth.Apply(c, state.Credential); err != nil || cfg.Cookie != raw || string(host.KV["cookie"]) != raw {
		t.Fatal("apply failed to persist the credential")
	}
	if err := initPlugin(c, "uin=42; qm_keyst=old"); err != nil {
		t.Fatal(err)
	}
	if cfg.Cookie != "uin=42; qm_keyst=old" {
		t.Fatal("stored cookie replaced the host credential")
	}
	host.Config = map[string]string{"cookie": "uin=43; qm_keyst=config"}
	if err := initPlugin(c, ""); err != nil || cfg.Cookie != "uin=43; qm_keyst=config" {
		t.Fatal("stored cookie replaced a different configured account")
	}
}

func TestAutoRenewManualCookie(t *testing.T) {
	host := cookieTestHost(t)
	const manual = "uin=o0042; qm_keyst=manual"
	const saved = "uin=42; qqmusic_key=stored; psrf_musickey_createtime=200"
	host.Config = map[string]any{"cookie": manual, "auto_renew": true}
	host.KV["cookie"] = []byte(saved)
	host.Transport = cookieTransport(func(r *http.Request) (*http.Response, error) {
		var req struct{ Comm struct{ Authst string } }
		if json.NewDecoder(r.Body).Decode(&req) != nil || req.Comm.Authst != "manual" {
			t.Fatal("status checked the wrong cookie")
		}
		return cookieResponse(cookieTestValid), nil
	})
	c := &pluginsdk.Context{}
	if err := initPlugin(c, ""); err != nil {
		t.Fatal(err)
	}
	if status, err := (authenticator{}).Status(c); err != nil || !status.Authenticated {
		t.Fatal("manual cookie was not accepted")
	}
	if got, err := activeCookie(c); err != nil || got != manual || string(host.KV["cookie"]) != saved {
		t.Fatal("manual cookie or stored credential changed")
	}

	cfg.Cookie = manual + "; psrf_musickey_createtime=100"
	if got, err := activeCookie(c); err != nil || got != saved {
		t.Fatal("newer credential from another instance was ignored")
	}
}

func TestSearchUsesCurrentLogin(t *testing.T) {
	host := cookieTestHost(t)
	c := &pluginsdk.Context{}
	const login = "uin=42; qqmusic_key=valid"
	cfg.Cookie = login
	expected := login
	host.Transport = cookieTransport(func(r *http.Request) (*http.Response, error) {
		var body struct{ Req, Req1 struct{ Method string } }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Req1.Method == "GetLoginUserInfo" {
			return cookieResponse(cookieTestExpired), nil
		}
		if body.Req.Method != "DoSearchForQQMusicDesktop" || r.Header.Get("Cookie") != expected {
			t.Fatal("wrong search session")
		}
		return cookieResponse(`{"code":0,"req":{"code":0,"data":{}}}`), nil
	})
	search := func() {
		t.Helper()
		if _, _, err := (provider{}).Search(c, "test", 10, 0); err != nil {
			t.Fatal(err)
		}
	}
	search()
	auth := authenticator{}
	if status, err := auth.Status(c); err != nil || status.Authenticated {
		t.Fatal("expected login expiry")
	}
	expected = ""
	search()
	if err := auth.Apply(c, login); err != nil {
		t.Fatal(err)
	}
	expected = login
	search()
}

func TestCookieCheckErrors(t *testing.T) {
	host := cookieTestHost(t)
	cfg.Cookie = "uin=42; qqmusic_key=private"
	for _, body := range []string{"", `{}`, `{"code":0,"req1":{"code":0,"data":{}}}`,
		`{"code":0,"req1":{"code":500,"message":"private"}}`, "redirect", "network"} {
		host.Transport = cookieTransport(func(r *http.Request) (*http.Response, error) {
			switch body {
			case "redirect":
				if r.URL.Host != "u.y.qq.com" {
					t.Fatal("followed a redirect")
				}
				resp := cookieResponse("")
				resp.StatusCode = http.StatusTemporaryRedirect
				resp.Header = http.Header{"Location": {"https://example.org/private"}}
				return resp, nil
			case "network":
				return nil, errors.New("private")
			}
			return cookieResponse(body), nil
		})
		_, err := (authenticator{}).Status(&pluginsdk.Context{})
		if err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("expected a sanitized service error")
		}
	}
}

func TestCookieRenewal(t *testing.T) {
	const fields = "uin=42; qqmusic_key=old; psrf_qqopenid=id; psrf_qqrefresh_token=rt; psrf_qqaccess_token=at; " +
		"psrf_access_token_expiresAt=123; euin=old; psrf_qqunionid=keep; extra=keep=="
	now := time.Now().Unix()
	raw := fmt.Sprintf("%s; psrf_musickey_createtime=%d", fields, now-21*3600)
	for _, mode := range []string{"disabled", "missing fields", "success", "rejected", "renewal failed", "expired", "concurrent login", "prior login"} {
		t.Run(mode, func(t *testing.T) {
			host := cookieTestHost(t)
			initial := raw
			switch mode {
			case "disabled":
				host.Config = map[string]bool{"auto_renew": false}
			case "missing fields":
				initial = fmt.Sprintf("uin=42; qm_keyst=old; psrf_musickey_createtime=%d; psrf_qqunionid=keep; extra=keep==", now-21*3600)
			}
			host.KV["cookie"] = []byte(initial)
			if mode == "prior login" {
				host.KV["cookie"] = []byte("uin=43; qqmusic_key=other")
			}
			c := &pluginsdk.Context{}
			if err := initPlugin(c, initial); err != nil {
				t.Fatal(err)
			}
			calls := 0
			host.Transport = cookieTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				var request struct {
					Comm struct{ Authst string }
					Req1 struct {
						Module, Method string
						Param          struct {
							RefreshToken string `json:"refresh_token"`
						}
					}
				}
				if json.NewDecoder(r.Body).Decode(&request) != nil || r.URL.Scheme != "https" {
					t.Fatal("invalid request")
				}
				if request.Req1.Method == "QQLogin" {
					wantToken := "rt"
					if mode == "missing fields" {
						wantToken = ""
					}
					if calls != 1 || r.URL.Host != "u6.y.qq.com" || request.Req1.Module != "QQConnectLogin.LoginServer" || request.Req1.Param.RefreshToken != wantToken {
						t.Fatal("invalid renewal request")
					}
					switch mode {
					case "concurrent login":
						host.KV["cookie"] = []byte("uin=43; qqmusic_key=other")
						host.KV["expired"] = []byte("other")
					case "renewal failed", "expired":
						return cookieResponse(cookieTestExpired), nil
					}
					return cookieResponse(fmt.Sprintf(`{"code":0,"req1":{"code":0,"data":{
						"musickey":"new","musickeyCreateTime":%d,"refresh_token":"rotated","login_type":2,
						"access_token":"access","openid":"open","expired_at":456,"encryptUin":"encrypted"
					}}}`, now)), nil
				}
				if r.URL.Host != "u.y.qq.com" || request.Req1.Method != "GetLoginUserInfo" {
					t.Fatal("unexpected login check")
				}
				switch request.Comm.Authst {
				case "new":
					if mode == "rejected" {
						return cookieResponse(cookieTestExpired), nil
					}
				case "old":
					if mode == "expired" {
						return cookieResponse(cookieTestExpired), nil
					}
				default:
					t.Fatal("unexpected session")
				}
				return cookieResponse(cookieTestValid), nil
			})
			status, err := (authenticator{}).Status(c)
			saved := string(host.KV["cookie"])
			if mode == "concurrent login" {
				if err == nil || calls != 2 || parseCookieValue(saved, "qqmusic_key") != "other" || string(host.KV["expired"]) != "other" {
					t.Fatal("stale renewal affected a newer session")
				}
				return
			}
			if err != nil || status.Authenticated != (mode != "expired") {
				t.Fatal("incorrect login state")
			}
			if mode != "prior login" && cfg.Cookie != saved {
				t.Fatal("instance and KV differ")
			}
			switch mode {
			case "success", "missing fields":
				if calls != 2 || cookieCreated(saved) != now {
					t.Fatal("renewal did not advance the creation time")
				}
				for name, want := range map[string]string{
					"qqmusic_key": "new", "qm_keyst": "new", "login_type": "2",
					"psrf_qqrefresh_token": "rotated", "psrf_qqaccess_token": "access",
					"psrf_qqopenid": "open", "psrf_access_token_expiresAt": "456", "euin": "encrypted",
					"psrf_qqunionid": "keep", "extra": "keep==",
				} {
					if parseCookieValue(saved, name) != want {
						t.Errorf("wrong renewed field %s", name)
					}
				}
			case "rejected":
				if calls != 3 || saved != initial {
					t.Fatal("unverified renewal replaced the active credential")
				}
			case "prior login":
				if calls != 1 || parseCookieValue(saved, "qqmusic_key") != "other" {
					t.Fatal("replaced other account")
				}
			case "renewal failed", "expired":
				if len(host.Logs) != 1 || host.Logs[0].Level != pluginsdk.LevelWarn || strings.Contains(host.Logs[0].Message, "qqmusic_key") {
					t.Fatalf("unexpected renewal log: %+v", host.Logs)
				}
				if calls != 2 || saved != initial || (host.KV["expired"] != nil) != (mode == "expired") {
					t.Fatal("renewal failure did not check the original session")
				}
			default:
				if calls != 1 || saved != initial {
					t.Fatal("unexpected renewal")
				}
			}
		})
	}
}

func TestRenewalWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := cookieTestHost(t)
		c := &pluginsdk.Context{}
		if err := initPlugin(c, ""); err != nil {
			t.Fatal(err)
		}
		renewals := 0
		h.Transport = cookieTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host == "u6.y.qq.com" {
				renewals++
				return cookieResponse(cookieTestExpired), nil
			}
			return cookieResponse(cookieTestValid), nil
		})
		for _, tt := range []struct {
			age  time.Duration
			want int
		}{
			{0, 0}, {20 * time.Hour, 0}, {20*time.Hour + time.Second, 1},
			{24*time.Hour - time.Second, 1}, {24 * time.Hour, 0},
		} {
			cfg.Cookie = fmt.Sprintf("uin=42; qqmusic_key=old; psrf_musickey_createtime=%d", time.Now().Add(-tt.age).Unix())
			renewals = 0
			if _, err := (authenticator{}).Status(c); err != nil || renewals != tt.want {
				t.Errorf("age %v: renewals=%d, err=%v", tt.age, renewals, err)
			}
		}
	})
}

func TestShortCallValidatesWithoutRenewal(t *testing.T) {
	h := cookieTestHost(t)
	setter, ok := any(h).(interface{ SetDeadline(time.Time) })
	if !ok {
		t.Skip("当前 SDK 未提供调用截止时间")
	}
	cfg.AutoRenew = true
	cfg.Cookie = fmt.Sprintf("uin=42; qqmusic_key=old; psrf_musickey_createtime=%d", time.Now().Add(-21*time.Hour).Unix())
	setter.SetDeadline(time.Now().Add(500 * time.Millisecond))
	calls := 0
	h.Transport = cookieTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "u6.y.qq.com" {
			t.Fatal("unexpected renewal")
		}
		calls++
		return cookieResponse(cookieTestValid), nil
	})
	var status pluginsdk.AuthStatus
	if err := h.Call("auth.status", nil, nil, &status); err != nil || !status.Authenticated || calls != 1 {
		t.Fatalf("status = %+v, error = %v, calls = %d", status, err, calls)
	}
}
