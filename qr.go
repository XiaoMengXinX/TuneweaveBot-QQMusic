package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/XiaoMengXinX/TuneweaveBot/pluginsdk"
)

const (
	qrLoginBase    = "https://ssl.ptlogin2.qq.com"
	qrAppID        = "716027609"
	qrClientID     = "100497308"
	qrAuthorizeURL = "https://graph.qq.com/oauth2.0/authorize"
	qrJump         = "https://graph.qq.com/oauth2.0/login_jump"
	qrRedirect     = "https://y.qq.com/portal/wx_redirect.html?login_type=1&surl=https://y.qq.com/"
)

// check_sig 和 authorize 的凭据在重定向响应中，各步显式传递所需的 Cookie。
func qrDo(req *http.Request) (*http.Response, error) {
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Referer", "https://xui.ptlogin2.qq.com/")
	httpClient := *client
	httpClient.Jar = nil
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := httpClient.Do(req)
	if err != nil {
		// url.Error 可能包含完整的登录参数。
		return nil, requestFailure("扫码登录请求 "+req.URL.Path+" 失败", err)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusFound {
		resp.Body.Close()
		return nil, fmt.Errorf("QQ扫码登录%s返回HTTP %d", req.URL.Path, resp.StatusCode)
	}
	return resp, nil
}

func beginQR(_ *pluginsdk.Context) (*pluginsdk.AuthChallenge, error) {
	query := url.Values{
		"appid": {qrAppID}, "daid": {"383"}, "pt_3rd_aid": {qrClientID},
		"e": {"2"}, "l": {"M"}, "s": {"3"}, "d": {"72"}, "v": {"4"},
		"t": {"0." + strconv.FormatInt(time.Now().UnixNano(), 10)},
	}
	req, _ := http.NewRequest(http.MethodGet, qrLoginBase+"/ptqrshow?"+query.Encode(), nil)
	resp, err := qrDo(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	png, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取登录二维码失败：%w", err)
	}
	if http.DetectContentType(png) != "image/png" {
		return nil, errors.New("QQ登录二维码图片无效")
	}
	for _, cookie := range qrCookies(resp) {
		if cookie.Name == "qrsig" && cookie.Value != "" {
			return &pluginsdk.AuthChallenge{
				Type:      pluginsdk.AuthQR,
				ExpiresIn: 120,
				Content:   "data:image/png;base64," + base64.StdEncoding.EncodeToString(png),
				Key:       cookie.Value,
			}, nil
		}
	}
	return nil, errors.New("QQ登录二维码缺少qrsig")
}

func qrHash33(value string, seed uint32) string {
	for i := 0; i < len(value); i++ {
		seed = seed*33 + uint32(value[i])
	}
	return strconv.FormatUint(uint64(seed&0x7fffffff), 10)
}

// ptuiCB 的第1、3、6项分别是状态码、确认后的跳转地址和昵称。
var qrCallback = regexp.MustCompile(`^ptuiCB\(\s*'([0-9]+)'\s*,\s*'[^']*'\s*,\s*'([^']*)'\s*,\s*'[^']*'\s*,\s*'(?:\\.|[^'\\])*'\s*,\s*'((?:\\.|[^'\\])*)'\s*[,)]`)

func (authenticator) Poll(_ *pluginsdk.Context, key string) (*pluginsdk.AuthState, error) {
	sig := &http.Cookie{Name: "qrsig", Value: key}
	if key == "" || sig.Valid() != nil {
		return nil, errors.New("QQ扫码登录会话无效")
	}
	query := url.Values{
		"u1": {qrJump}, "ptqrtoken": {qrHash33(key, 0)}, "ptredirect": {"0"},
		"h": {"1"}, "t": {"1"}, "g": {"1"}, "from_ui": {"1"}, "ptlang": {"2052"},
		"action": {"0-0-" + strconv.FormatInt(time.Now().UnixMilli(), 10)},
		"js_ver": {"20102616"}, "js_type": {"1"}, "pt_uistyle": {"40"},
		"aid": {qrAppID}, "daid": {"383"}, "pt_3rd_aid": {qrClientID}, "has_onekey": {"1"},
	}
	req, _ := http.NewRequest(http.MethodGet, qrLoginBase+"/ptqrlogin?"+query.Encode(), nil)
	req.AddCookie(sig)
	resp, err := qrDo(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取扫码状态失败：%w", err)
	}
	fields := qrCallback.FindStringSubmatch(strings.TrimSpace(string(body)))
	if fields == nil {
		return nil, errors.New("QQ扫码状态响应无效")
	}
	nickname := strings.ReplaceAll(fields[3], `\'`, "'")
	switch fields[1] {
	case "66":
		return &pluginsdk.AuthState{State: pluginsdk.AuthWaiting}, nil
	case "67":
		return &pluginsdk.AuthState{State: pluginsdk.AuthScanned, Nickname: nickname}, nil
	case "65", "68":
		return &pluginsdk.AuthState{State: pluginsdk.AuthExpired}, nil
	case "0":
		// 确认后的票据只能兑换一次，失败时需要重新扫码。
		state, err := qrConfirm(resp, fields[2], nickname)
		if err != nil {
			return nil, pluginsdk.Fail(pluginsdk.CodeAuthRequired, err.Error())
		}
		return state, nil
	default:
		return nil, errors.New("未知的QQ扫码状态")
	}
}

// 代理可能合并 Set-Cookie，只有逗号后紧跟新 cookie 名时才分隔，保留 Expires 中的逗号。
var qrCookieBoundary = regexp.MustCompile(`,[ \t]*([A-Za-z0-9_-]+=)`)

func qrCookies(resp *http.Response) []*http.Cookie {
	var cookies []*http.Cookie
	for _, header := range resp.Header.Values("Set-Cookie") {
		for part := range strings.SplitSeq(qrCookieBoundary.ReplaceAllString(header, "\n$1"), "\n") {
			if c, err := http.ParseSetCookie(part); err == nil {
				cookies = append(cookies, c)
			}
		}
	}
	return cookies
}

func qrConfirm(poll *http.Response, jump, nickname string) (*pluginsdk.AuthState, error) {
	req, err := http.NewRequest(http.MethodGet, jump, nil)
	if err != nil || req.URL.Scheme != "https" || req.URL.Host != "ssl.ptlogin2.graph.qq.com" ||
		req.URL.EscapedPath() != "/check_sig" || req.URL.User != nil {
		return nil, errors.New("QQ扫码登录跳转地址无效")
	}
	// 回调中的 ptsigx 可以包含字面量 +，不能按表单里的空格解析。
	query, err := url.ParseQuery(strings.ReplaceAll(req.URL.RawQuery, "+", "%2B"))
	if err != nil || query.Get("uin") == "" || query.Get("ptsigx") == "" {
		return nil, errors.New("QQ扫码登录缺少确认参数")
	}
	req.URL.RawQuery = url.Values{
		"uin": {query.Get("uin")}, "ptsigx": {query.Get("ptsigx")},
		"pttype": {"1"}, "service": {"ptqrlogin"}, "nodirect": {"0"},
		"s_url": {qrJump}, "ptlang": {"2052"}, "ptredirect": {"100"},
		"aid": {qrAppID}, "daid": {"383"}, "pt_3rd_aid": {qrClientID},
		"j_later": {"0"}, "low_login_hour": {"0"}, "regmaster": {"0"},
		"pt_login_type": {"3"}, "pt_aid": {"0"}, "pt_aaid": {"16"}, "pt_light": {"0"},
	}.Encode()
	jar, _ := cookiejar.New(nil)
	jar.SetCookies(poll.Request.URL, qrCookies(poll))
	for _, cookie := range jar.Cookies(req.URL) {
		req.AddCookie(cookie)
	}
	resp, err := qrDo(req)
	if err != nil {
		return nil, err
	}
	resp.Body.Close()
	jar.SetCookies(req.URL, qrCookies(resp))
	target, _ := url.Parse(qrAuthorizeURL)
	cookies := jar.Cookies(target)
	// 同名 Cookie 可能分别来自 qq.com 和 graph.qq.com，授权表单和请求头使用同一个值。
	var skey *http.Cookie
	others := cookies[:0]
	for _, cookie := range cookies {
		if cookie.Name != "p_skey" {
			others = append(others, cookie)
		} else if skey == nil && cookie.Value != "" {
			skey = cookie
		}
	}
	if skey == nil {
		return nil, fmt.Errorf("QQ登录确认缺少p_skey（check_sig HTTP %d，Set-Cookie %d条，授权可用%d条）",
			resp.StatusCode, len(resp.Header.Values("Set-Cookie")), len(cookies))
	}
	code, err := qrAuthorize(skey, others)
	if err != nil {
		return nil, err
	}
	return qrMusicLogin(code, nickname)
}

func qrAuthorize(skey *http.Cookie, cookies []*http.Cookie) (string, error) {
	var ui [16]byte
	rand.Read(ui[:])
	ui[6] = ui[6]&0x0f | 0x40
	ui[8] = ui[8]&0x3f | 0x80
	state := rand.Text()
	form := url.Values{
		"response_type": {"code"}, "client_id": {qrClientID}, "redirect_uri": {qrRedirect},
		"scope": {"get_user_info"}, "state": {state}, "switch": {""},
		"from_ptlogin": {"1"}, "src": {"1"}, "update_auth": {"1"}, "openapi": {"1010_1030"},
		"g_tk": {qrHash33(skey.Value, 5381)}, "auth_time": {strconv.FormatInt(time.Now().UnixMilli(), 10)},
		"ui": {fmt.Sprintf("%x-%x-%x-%x-%x", ui[:4], ui[4:6], ui[6:8], ui[8:10], ui[10:])},
	}
	req, _ := http.NewRequest(http.MethodPost, qrAuthorizeURL, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(skey)
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	resp, err := qrDo(req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	redirect, err := resp.Location()
	if err != nil || resp.StatusCode != http.StatusFound || redirect.Scheme != "https" ||
		redirect.Host != "y.qq.com" || redirect.Path != "/portal/wx_redirect.html" {
		return "", errors.New("QQ授权未返回QQ音乐回调地址")
	}
	query := redirect.Query()
	if query.Get("state") != state || query.Get("code") == "" {
		return "", errors.New("QQ音乐授权回调参数无效")
	}
	return query.Get("code"), nil
}

func qrMusicLogin(code, nickname string) (*pluginsdk.AuthState, error) {
	payload := map[string]any{
		"comm": map[string]any{"ct": 24, "cv": 0, "format": "json", "tmeLoginType": 2},
		"req1": map[string]any{
			"module": "QQConnectLogin.LoginServer", "method": "QQLogin",
			"param": map[string]string{"code": code},
		},
	}
	var data struct {
		cookieRefreshData
		MusicID    json.Number `json:"musicid"`
		StrMusicID string      `json:"str_musicid"`
	}
	ok, err := cookieRequest("https://u.y.qq.com/cgi-bin/musicu.fcg", payload, &data)
	if err != nil {
		return nil, err
	}
	id := data.StrMusicID
	if id == "" {
		id = data.MusicID.String()
	}
	uid, err := strconv.ParseUint(id, 10, 64)
	if !ok || err != nil || uid == 0 || data.MusicKey == "" || data.MusicKey == "0" {
		return nil, errors.New("QQ音乐登录凭据无效")
	}
	fields := map[string]string{"uin": id, "qm_str_musicid": id, "login_type": "2"}
	cookie, err := data.updateCookie(fields)
	if err != nil {
		return nil, err
	}
	valid, err := cookieValidate(cookie)
	if err != nil {
		return nil, err
	}
	if !valid {
		return &pluginsdk.AuthState{State: pluginsdk.AuthExpired}, nil
	}
	return loginSuccess(cookie, nickname), nil
}
