package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/XiaoMengXinX/TuneweaveBot/pluginsdk"
)

func qqRequest(req *http.Request, out any) error {
	req.Header.Set("Referer", "https://y.qq.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	// 签名请求的 POST body 可能包含凭据，禁止 307/308 转发。
	hc := *client
	hc.Jar = nil
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := hc.Do(req)
	if err != nil {
		return errors.New("QQ音乐请求失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return pluginsdk.Fail(pluginsdk.CodeRateLimited, "QQ音乐请求过于频繁")
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("QQ音乐 HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return errors.New("QQ音乐响应格式异常")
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
		Code int `json:"code"`
		Req  struct {
			Code int `json:"code"`
			Data *T  `json:"data"`
		} `json:"req"`
	}
	if err := qqRequest(req, &result); err != nil {
		return err
	}
	if result.Code != 0 || result.Req.Code != 0 {
		message := fmt.Sprintf("QQ音乐 %s 返回 %d/%d", method, result.Code, result.Req.Code)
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
