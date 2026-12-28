package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/XiaoMengXinX/TuneweaveBot/pluginsdk"
)

func parseCookieValue(cookie, key string) string {
	if key == "" {
		return ""
	}
	for part := range strings.SplitSeq(cookie, ";") {
		name, value, ok := strings.Cut(part, "=")
		if ok && strings.TrimSpace(name) == key {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func qqLoginType(cookie string) int {
	n, err := strconv.Atoi(parseCookieValue(cookie, "login_type"))
	if err != nil {
		return 2
	}
	return n
}

func parseQQAuth(cookie string) (uin, key string) {
	uin = strings.TrimLeft(parseCookieValue(cookie, "uin"), "oO")
	id, err := strconv.ParseUint(uin, 10, 64)
	if err != nil {
		id = 0
	}
	key = parseCookieValue(cookie, "qqmusic_key")
	if key == "" {
		key = parseCookieValue(cookie, "qm_keyst")
	}
	return strconv.FormatUint(id, 10), key
}

// 返回校验前的 KV 快照，续期时用它做 CAS，避免覆盖同时发生的登录。
func cookieLoad(c *pluginsdk.Context) ([]byte, error) {
	created := cookieCreated(cfg.Cookie)
	// 手填 Cookie 缺少时间戳时，无法判断 KV 中的凭据是否更新。
	if cfg.Cookie != "" && (!cfg.AutoRenew || created <= 0) {
		return nil, nil
	}
	value, found, err := c.KVGet("cookie")
	if err != nil {
		return nil, requestFailure("凭据读取失败", err)
	}
	if !found {
		return nil, nil
	}
	saved := string(value)
	if cfg.Cookie != "" {
		uid, _ := parseQQAuth(cfg.Cookie)
		savedUID, _ := parseQQAuth(saved)
		if uid != savedUID || cookieCreated(saved) <= created {
			return value, nil
		}
	}
	cfg.Cookie = saved
	return value, nil
}

func cookieSave(c *pluginsdk.Context, credential string) error {
	if err := c.KVSet("cookie", []byte(credential)); err != nil {
		return requestFailure("凭据保存失败", err)
	}
	cfg.Cookie = credential
	return c.KVDelete("expired")
}

func (authenticator) Status(c *pluginsdk.Context) (pluginsdk.AuthStatus, error) {
	previous, err := cookieLoad(c)
	if err != nil {
		return pluginsdk.AuthStatus{}, err
	}
	raw := strings.TrimSpace(cfg.Cookie)
	if raw == "" {
		return pluginsdk.AuthStatus{}, nil
	}
	// 续期由创建时间触发。未取得可用的新凭据时，再检查原会话。
	var updated string
	// 续期还需校验新凭据，临近截止时直接检查原会话。
	renew := cfg.AutoRenew
	if host, ok := any(c).(interface{ Remaining() (time.Duration, bool) }); ok && renew {
		if left, timed := host.Remaining(); timed && left < time.Second {
			renew = false
			c.Log(pluginsdk.LevelDebug, "剩余时间不足，跳过凭据续期")
		}
	}
	if renew {
		updated, err = cookieRenew(raw, previous)
		if err != nil {
			c.Log(pluginsdk.LevelWarn, "凭据续期失败："+err.Error())
		}
	}
	if updated != "" {
		swapped, err := c.KVCompareAndSwap("cookie", previous, []byte(updated))
		if err != nil {
			return pluginsdk.AuthStatus{}, err
		}
		if !swapped {
			return pluginsdk.AuthStatus{}, errors.New("QQ音乐凭据已变更，跳过本次检查结果")
		}
		cfg.Cookie = updated
	} else {
		valid, err := cookieValidate(raw)
		if err != nil {
			return pluginsdk.AuthStatus{}, err
		}
		if !valid {
			digest := sha256.Sum256([]byte(raw))
			return pluginsdk.AuthStatus{}, c.KVSet("expired", digest[:])
		}
	}
	return pluginsdk.AuthStatus{Authenticated: true}, c.KVDelete("expired")
}

// Status 和点歌可能在不同实例上运行。失效标记仅匹配被拒的凭据。
func activeCookie(c *pluginsdk.Context) (string, error) {
	if cfg.AutoRenew {
		if _, err := cookieLoad(c); err != nil {
			return "", err
		}
	}
	raw := strings.TrimSpace(cfg.Cookie)
	if raw == "" {
		return "", nil
	}
	expired, _, err := c.KVGet("expired")
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256([]byte(raw))
	if bytes.Equal(expired, digest[:]) {
		return "", nil
	}
	return raw, nil
}

func (authenticator) Submit(_ *pluginsdk.Context, _, token string) (*pluginsdk.AuthState, error) {
	raw := strings.TrimSpace(token)
	if prefix, value, ok := strings.Cut(raw, ":"); ok && strings.EqualFold(prefix, "Cookie") {
		raw = strings.TrimSpace(value)
	}
	raw = strings.TrimSpace(strings.Trim(raw, "`'\""))
	valid, err := cookieValidate(raw)
	if err != nil {
		return nil, err
	}
	if !valid {
		return &pluginsdk.AuthState{State: pluginsdk.AuthExpired}, nil
	}
	return loginSuccess(raw, ""), nil
}

func loginFields(raw string) (uin, key string, ok bool) {
	uin, key = parseQQAuth(raw)
	return uin, key, uin != "0" && key != "" && !strings.ContainsAny(raw, "\r\n")
}

func cookieValidate(raw string) (bool, error) {
	uin, key, ok := loginFields(raw)
	if !ok {
		return false, nil
	}
	payload := map[string]any{
		"comm": map[string]any{
			"ct": 24, "cv": 0, "format": "json",
			"uin": uin, "authst": key, "tmeLoginType": qqLoginType(raw),
		},
		"req1": map[string]any{
			"module": "music.UserInfo.userInfoServer", "method": "GetLoginUserInfo",
			"param": struct{}{},
		},
	}
	var data struct {
		Info struct {
			RetCode *int `json:"retCode"`
		} `json:"info"`
	}
	ok, err := cookieRequest("https://u.y.qq.com/cgi-bin/musicu.fcg", payload, &data)
	if !ok {
		return false, err
	}
	if data.Info.RetCode == nil || *data.Info.RetCode != 0 {
		return false, errors.New("QQ音乐登录信息异常")
	}
	return true, nil
}

// 凭据仅随 POST 发送到指定接口。网络错误和异常响应不能被宿主当成凭据过期。
func cookieRequest(endpoint string, payload, data any) (bool, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return false, err
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	var result struct {
		Code *int `json:"code"`
		Req1 struct {
			Code *int            `json:"code"`
			Data json.RawMessage `json:"data"`
		} `json:"req1"`
	}
	if err := qqRequest(req, &result); err != nil {
		return false, err
	}
	if result.Code == nil || *result.Code != 0 || result.Req1.Code == nil {
		return false, errors.New("QQ音乐认证响应异常")
	}
	switch *result.Req1.Code {
	case 1000, 104400, 104401:
		return false, nil
	case 0:
		if json.Unmarshal(result.Req1.Data, data) == nil {
			return true, nil
		}
	}
	return false, errors.New("QQ音乐认证结果异常")
}

type cookieRefreshData struct {
	MusicKey     string      `json:"musickey"`
	Created      json.Number `json:"musickeyCreateTime"`
	AccessToken  string      `json:"access_token"`
	RefreshToken string      `json:"refresh_token"`
	OpenID       string      `json:"openid"`
	ExpiresAt    json.Number `json:"expired_at"`
	EncryptUin   string      `json:"encryptUin"`
	UnionID      string      `json:"unionid"`
	LoginType    json.Number `json:"login_type"`
}

func cookieCreated(raw string) int64 {
	created, err := strconv.ParseInt(parseCookieValue(raw, "psrf_musickey_createtime"), 10, 64)
	if err != nil {
		return 0
	}
	return created
}

func cookieRenew(raw string, previous []byte) (string, error) {
	created := cookieCreated(raw)
	age := time.Now().Unix() - created
	if created <= 0 || age <= 20*3600 || age >= 24*3600 {
		return "", nil
	}
	uin, key, ok := loginFields(raw)
	if !ok {
		return "", nil
	}
	if previous != nil {
		if saved, _ := parseQQAuth(string(previous)); saved != uin {
			return "", nil
		}
	}
	fields := make(map[string]string)
	for part := range strings.SplitSeq(raw, ";") {
		if name, value, ok := strings.Cut(part, "="); ok {
			name = strings.TrimSpace(name)
			if _, found := fields[name]; !found {
				fields[name] = strings.TrimSpace(value)
			}
		}
	}
	param := map[string]any{
		"onlyNeedAccessToken": 0, "forceRefreshToken": 0,
		"psrf_qqopenid": fields["psrf_qqopenid"], "refresh_token": fields["psrf_qqrefresh_token"],
		"access_token": fields["psrf_qqaccess_token"], "expired_at": fields["psrf_access_token_expiresAt"],
		"musicid": json.Number(uin), "str_musicid": uin, "encryptUin": fields["euin"],
		"musickey": key, "musickeyCreateTime": created, "unionid": fields["psrf_qqunionid"],
	}
	payload := map[string]any{
		"code": 0,
		"req1": map[string]any{
			"code": 0, "module": "QQConnectLogin.LoginServer", "method": "QQLogin", "param": param,
		},
	}
	var data cookieRefreshData
	ok, err := cookieRequest("https://u6.y.qq.com/cgi-bin/musicu.fcg?format=json&inCharset=utf8&outCharset=utf8", payload, &data)
	if err != nil {
		return "", err
	}
	next, err := data.Created.Int64()
	if !ok || data.MusicKey == "" || data.MusicKey == "0" || err != nil || next <= created {
		return "", errors.New("QQ音乐未返回新凭据")
	}
	updated, err := data.updateCookie(fields)
	if err != nil {
		return "", err
	}
	valid, err := cookieValidate(updated)
	if err != nil {
		return "", err
	}
	if !valid {
		return "", errors.New("QQ音乐续期校验失败")
	}
	return updated, nil
}

func (data cookieRefreshData) updateCookie(fields map[string]string) (string, error) {
	fields["qqmusic_key"], fields["qm_keyst"] = data.MusicKey, data.MusicKey
	fields["psrf_musickey_createtime"] = data.Created.String()
	for name, value := range map[string]string{
		"psrf_qqrefresh_token": data.RefreshToken, "psrf_qqaccess_token": data.AccessToken,
		"psrf_qqopenid": data.OpenID, "psrf_qqunionid": data.UnionID,
		"euin": data.EncryptUin, "login_type": data.LoginType.String(),
		"psrf_access_token_expiresAt": data.ExpiresAt.String(),
	} {
		if value != "" && value != "0" {
			fields[name] = value
		}
	}
	parts := make([]string, 0, len(fields))
	for name, value := range fields {
		if strings.ContainsAny(value, ";\r\n") {
			return "", errors.New("QQ音乐续期字段异常")
		}
		parts = append(parts, name+"="+value)
	}
	sort.Strings(parts)
	return strings.Join(parts, "; "), nil
}
