package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/XiaoMengXinX/TuneweaveBot/pluginsdk"
)

// 登录参数可能出现在 URL 和底层错误文本中，只回传可确认的原因。
func requestFailure(action string, err error) error {
	host, _ := errors.AsType[*pluginsdk.Error](err)

	if sdk, ok := any(host).(interface{ LogCause() error }); ok && host != nil {
		if cause := sdk.LogCause(); cause != nil {
			return fmt.Errorf("%s：%w", action, cause)
		}
	}
	for _, cause := range []error{context.DeadlineExceeded, context.Canceled, io.EOF, io.ErrUnexpectedEOF} {
		if errors.Is(err, cause) || (host != nil && host.Message == cause.Error()) {
			return fmt.Errorf("%s：%w", action, cause)
		}
	}
	return errors.New(action)
}

func qqRequest(req *http.Request, out any) error {
	req.Header.Set("Referer", "https://y.qq.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	// 签名请求的 POST body 可能包含凭据，禁止 307/308 转发。
	hc := *client
	hc.Jar = nil
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := hc.Do(req)
	if err != nil {
		return requestFailure("QQ音乐请求失败", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return pluginsdk.Fail(pluginsdk.CodeRateLimited, "QQ音乐请求过于频繁")
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("QQ音乐 HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		if syntax, ok := errors.AsType[*json.SyntaxError](err); ok {
			return fmt.Errorf("响应 JSON 语法错误（第 %d 字节）", syntax.Offset)
		}
		return fmt.Errorf("解析响应失败：%w", err)
	}
	return nil
}

func qqRPC[T any](module, method string, param map[string]any, cookie string, out *T) error {
	comm := map[string]any{"ct": 19, "cv": 13020508, "v": 13020508, "format": "json"}
	if method == "DoSearchForQQMusicDesktop" {
		comm = map[string]any{"ct": "19", "cv": "1859", "uin": "0"}
	}
	uin, key := parseQQAuth(cookie)
	if key != "" {
		comm["qq"], comm["uin"], comm["authst"], comm["tmeLoginType"] = uin, uin, key, qqLoginType(cookie)
	}
	if method == "UrlGetVkey" {
		param["uin"] = uin
	}
	body, err := json.Marshal(map[string]any{
		"comm": comm,
		"req":  map[string]any{"module": module, "method": method, "param": param},
	})
	if err != nil {
		return err
	}
	endpoint, contentType := "https://u.y.qq.com/cgi-bin/musicu.fcg", "application/x-www-form-urlencoded"
	if method != "DoSearchForQQMusicDesktop" {
		endpoint = "https://u.y.qq.com/cgi-bin/musics.fcg?format=json&sign=" + qqSign(body)
		contentType = "application/json"
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	var result struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Req     struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Data    *T     `json:"data"`
		} `json:"req"`
	}
	if err := qqRequest(req, &result); err != nil {
		return err
	}
	if result.Code != 0 || result.Req.Code != 0 {
		message := fmt.Sprintf("QQ音乐 %s 返回 %d/%d", method, result.Code, result.Req.Code)
		if detail := cmp.Or(result.Req.Message, result.Message); detail != "" {
			message += " " + detail
		}
		switch result.Req.Code {
		case 404:
			return pluginsdk.Fail(pluginsdk.CodeNotFound, message)
		case 2001:
			return pluginsdk.Fail(pluginsdk.CodeRateLimited, message)
		}
		return errors.New(message)
	}
	if result.Req.Data == nil {
		return fmt.Errorf("QQ音乐 %s 数据格式异常", method)
	}
	*out = *result.Req.Data
	return nil
}

func qqDetail(id string) (*qqSong, error) {
	param := map[string]any{"song_type": 0}
	number, err := strconv.ParseInt(id, 10, 64)
	if err == nil {
		param["song_id"] = number
	} else {
		param["song_mid"] = id
	}
	var result struct {
		Song qqSong `json:"track_info"`
	}
	if err := qqRPC("music.pf_song_detail_svr", "get_song_detail_yqq", param, "", &result); err != nil {
		return nil, err
	}
	song := &result.Song
	if song.MID == "" || (err == nil && song.ID != number) || (err != nil && song.MID != id) {
		return nil, pluginsdk.Fail(pluginsdk.CodeNotFound, "QQ音乐未找到歌曲")
	}
	return song, nil
}

func resolveDetail(ref pluginsdk.Ref) (*qqSong, error) {
	if ref.ResolveData != "" && isSongMID(ref.ID) {
		var song qqSong
		if json.Unmarshal([]byte(ref.ResolveData), &song) == nil && song.MID == ref.ID {
			return &song, nil
		}
	}
	return qqDetail(ref.ID)
}
