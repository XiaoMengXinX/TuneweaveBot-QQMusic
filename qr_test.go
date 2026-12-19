package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"github.com/XiaoMengXinX/TuneweaveBot/pluginsdk"
)

func TestQRBeginAndPoll(t *testing.T) {
	host := cookieTestHost(t)
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	host.Transport = cookieTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "ssl.ptlogin2.qq.com" || r.URL.Path != "/ptqrshow" || r.Header.Get("Cookie") != "" {
			t.Fatal("expected anonymous QR request")
		}
		resp := cookieResponse(img.String())
		resp.Header = http.Header{"Set-Cookie": {"qrsig=test-sig; Secure; HttpOnly"}}
		return resp, nil
	})
	var challenge pluginsdk.AuthChallenge
	if err := host.Call("auth.begin", nil, nil, &challenge); err != nil {
		t.Fatal(err)
	}
	if challenge.Type != pluginsdk.AuthQR || challenge.Content != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(img.Bytes()) {
		t.Fatal("invalid QR image")
	}

	for _, test := range []struct{ code, state, nick string }{
		{"66", pluginsdk.AuthWaiting, ""},
		{"67", pluginsdk.AuthScanned, "O'Neil"},
		{"65", pluginsdk.AuthExpired, ""},
		{"68", pluginsdk.AuthExpired, ""},
	} {
		t.Run(test.state+test.code, func(t *testing.T) {
			next := cookieTestHost(t)
			next.Transport = cookieTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path != "/ptqrlogin" || r.Header.Get("Cookie") != "qrsig=test-sig" || r.URL.Query().Get("ptqrtoken") != "18705680" {
					t.Fatal("poll did not use the challenge session")
				}
				return cookieResponse(`ptuiCB('` + test.code + `','0','','0','', 'O\'Neil','');`), nil
			})
			var state pluginsdk.AuthState
			if err := next.Call("auth.poll", map[string]string{"key": challenge.Key}, nil, &state); err != nil {
				t.Fatal(err)
			}
			if state.State != test.state || state.Nickname != test.nick || state.Credential != "" {
				t.Fatal("unexpected poll result")
			}
		})
	}
}

func TestQRConfirmed(t *testing.T) {
	for _, tc := range []struct {
		name, pollCookie string
		confirmation     []string
	}{
		{"poll cookie survives redirect", "p_skey=test-skey; Domain=qq.com; Secure", []string{"p_uin=o42; Domain=.graph.qq.com; Secure"}},
		{"more specific authorization path", "p_skey=old; Domain=qq.com; Secure", []string{"p_uin=o42; Domain=graph.qq.com; Secure", "p_skey=test-skey; Domain=graph.qq.com; Path=/oauth2.0; Secure"}},
		{"merged cookies and scoped deletion", "p_skey=old; Domain=qq.com; Secure", []string{
			"p_uin=o42; Domain=graph.qq.com; Expires=Wed, 18 Dec 2041 20:00:00 GMT, p_skey=test-skey; Domain=.graph.qq.com; Path=/; Secure",
			"p_skey=; Domain=qq.com; Max-Age=0",
			"session=private; Secure",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkQRConfirmed(t, tc.pollCookie, tc.confirmation)
		})
	}
}

func checkQRConfirmed(t *testing.T, pollCookie string, confirmation []string) {
	host := cookieTestHost(t)
	host.Transport = cookieTransport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Host + r.URL.Path {
		case "ssl.ptlogin2.qq.com/ptqrlogin":
			resp := cookieResponse(`ptuiCB('0','0','https://ssl.ptlogin2.graph.qq.com/check_sig?uin=42&ptsigx=a+b%2Bc%3D&ptredirect=0','0','登录成功','小明');`)
			resp.Header = http.Header{"Set-Cookie": {"uin=o42; Domain=.qq.com; Secure", "session=private; Secure", pollCookie}}
			return resp, nil
		case "ssl.ptlogin2.graph.qq.com/check_sig":
			q := r.URL.Query()
			if r.Header.Get("Cookie") != "uin=o42; "+strings.Split(pollCookie, ";")[0] || q.Get("ptsigx") != "a+b+c=" || q.Get("uin") != "42" ||
				q.Get("ptredirect") != "100" || q.Get("aid") != qrAppID || q.Get("pt_3rd_aid") != qrClientID ||
				q.Get("s_url") != qrJump || q.Get("service") != "ptqrlogin" {
				t.Fatal("unexpected check_sig session")
			}
			return &http.Response{StatusCode: 302, Header: http.Header{
				"Location": {qrJump}, "Set-Cookie": confirmation,
			}}, nil
		case "graph.qq.com/oauth2.0/authorize":
			if r.Method != http.MethodPost || r.FormValue("g_tk") != "384279150" || r.FormValue("state") == "" ||
				r.FormValue("client_id") != "100497308" || r.FormValue("redirect_uri") != qrRedirect ||
				r.Header.Get("Cookie") != "p_skey=test-skey; uin=o42; p_uin=o42" {
				t.Fatal("unexpected OAuth session")
			}
			return &http.Response{StatusCode: 302, Header: http.Header{
				"Location": {qrRedirect + "&state=" + r.FormValue("state") + "&code=test%2Bcode"},
			}}, nil
		case "u.y.qq.com/cgi-bin/musicu.fcg":
			var body struct {
				Req1 struct {
					Module, Method string
					Param          struct{ Code string }
				}
			}
			if r.Method != http.MethodPost || r.Header.Get("Cookie") != "" || json.NewDecoder(r.Body).Decode(&body) != nil {
				t.Fatal("unexpected authentication request")
			}
			if body.Req1.Method == "GetLoginUserInfo" {
				return cookieResponse(cookieTestValid), nil
			}
			if body.Req1.Module != "QQConnectLogin.LoginServer" || body.Req1.Method != "QQLogin" || body.Req1.Param.Code != "test+code" {
				t.Fatal("unexpected QQLogin request")
			}
			return cookieResponse(`{"code":0,"req1":{"code":0,"data":{"musicid":42,"musickey":"test-key","openid":"test-id","refresh_token":"test-refresh","musickeyCreateTime":1234}}}`), nil
		default:
			t.Fatal("unexpected redirect")
			return nil, nil
		}
	})
	state, err := (authenticator{}).Poll(&pluginsdk.Context{}, "test-sig")
	if err != nil {
		t.Fatal(err)
	}
	id, key := parseQQAuth(state.Credential)
	if state.State != pluginsdk.AuthSuccess || state.Nickname != "小明" || state.Persist == nil || state.Persist.Key != "cookie" ||
		id != "42" || key != "test-key" || parseCookieValue(state.Credential, "psrf_qqrefresh_token") != "test-refresh" ||
		strings.Contains(state.Credential, "test-skey") || len(host.Logs) != 0 {
		t.Fatal("unexpected login result")
	}
}

func TestQRRejectsInvalidResponses(t *testing.T) {
	host := cookieTestHost(t)
	for _, body := range []string{
		"invalid response",
		`ptuiCB('99','0','','0','','');`,
		`ptuiCB('0','0','https://example.org/check_sig?uin=42&ptsigx=private','0','','');`,
		`ptuiCB('0','0','https://ssl.ptlogin2.graph.qq.com/check_sig?uin=42&ptsigx=private','0','','');`,
	} {
		host.Transport = cookieTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/ptqrlogin" {
				return cookieResponse(body), nil
			}
			if r.URL.Host != "ssl.ptlogin2.graph.qq.com" {
				t.Fatal("untrusted redirect")
			}
			return nil, errors.New("private")
		})
		state, err := (authenticator{}).Poll(&pluginsdk.Context{}, "test-sig")
		if state != nil || err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("expected a sanitized error")
		}
	}
}

func TestQRRejectsUnboundCode(t *testing.T) {
	host := cookieTestHost(t)
	host.Transport = cookieTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "graph.qq.com" {
			t.Fatal("unexpected redirect")
		}
		return &http.Response{StatusCode: 302, Header: http.Header{
			"Location": {qrRedirect + "&state=wrong&code=private"},
		}}, nil
	})
	code, err := qrAuthorize(&http.Cookie{Name: "p_skey", Value: "test-skey"}, nil)
	if code != "" || err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("expected OAuth state mismatch")
	}
}

func TestQRConfirmationMissingSession(t *testing.T) {
	host := cookieTestHost(t)
	host.Transport = cookieTransport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/ptqrlogin":
			return cookieResponse(`ptuiCB('0','0','https://ssl.ptlogin2.graph.qq.com/check_sig?uin=42&ptsigx=private','0','','');`), nil
		case "/check_sig":
			return &http.Response{StatusCode: 302, Header: http.Header{
				"Location": {qrJump + "?token=private"}, "Set-Cookie": {"p_skey=private; Domain=.graph.qq.com; Max-Age=0"},
			}}, nil
		default:
			t.Fatal("attempted authorization with an expired cookie")
			return nil, nil
		}
	})
	state, err := (authenticator{}).Poll(&pluginsdk.Context{}, "test-sig")
	e, ok := errors.AsType[*pluginsdk.Error](err)
	if state != nil || !ok || e.Code != pluginsdk.CodeAuthRequired || !strings.Contains(e.Message, "302") || strings.Contains(e.Message, "private") {
		t.Fatal("expected terminal error with sanitized HTTP status")
	}
}
