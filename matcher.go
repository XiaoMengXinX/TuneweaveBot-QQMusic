package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/XiaoMengXinX/TuneweaveBot/pluginsdk"
)

var (
	shareLink  = regexp.MustCompile(`(?i)https?://[^\s<>"'，。！？；、（）【】《》“”「」]+`)
	songPath   = regexp.MustCompile(`^/(?:n/ryqq(?:_v2)?/song(?:Detail)?|n/yqq/song|song)/([a-zA-Z0-9]+)(?:\.html)?$`)
	sharePath  = regexp.MustCompile(`/(?:playsong|song|songDetail)(?:\.html|/index\.html)?$`)
	midPattern = regexp.MustCompile(`^[a-zA-Z0-9]{8,20}$`)
)

func songRef(mid string) pluginsdk.Ref {
	page := "https://y.qq.com/n/ryqq_v2/songDetail/" + mid
	return pluginsdk.Ref{Provider: providerName, ID: mid, PageURL: page, ShareText: page}
}

func isSongMID(id string) bool {
	return midPattern.MatchString(id) && strings.ContainsAny(id, "0123456789") &&
		strings.Trim(id, "0123456789") != ""
}

func isSongNumber(id string) bool {
	n, err := strconv.ParseUint(id, 10, 63)
	return err == nil && n > 0
}

func (provider) Match(_ *pluginsdk.Context, text string) (*pluginsdk.Ref, error) {
	id := strings.TrimSpace(text)
	bare := true
	if strings.Contains(id, "/") {
		var err error
		id, err = matchSongLink(id)
		if err != nil {
			return nil, err
		}
		bare = false
	} else if prefix, value, found := strings.Cut(id, ":"); found {
		switch strings.ToLower(strings.TrimSpace(prefix)) {
		case "qq", "qqmusic", "tencent":
			id = strings.TrimSpace(value)
			bare = false
		default:
			return nil, nil
		}
	}

	// 裸 MID 只认常见的 14 位格式，避免把其他平台的标识或搜索词当成歌曲。
	if (!bare || len(id) == 14 && strings.HasPrefix(id, "00")) && isSongMID(id) {
		ref := songRef(id)
		return &ref, nil
	}
	if (!bare || len(id) >= 5) && isSongNumber(id) {
		// 宿主在查缓存前只对带 Sub 的引用调用 Canonicalize。
		ref := songRef(id)
		ref.Sub = "songid"
		return &ref, nil
	}
	return nil, nil
}

func (provider) Canonicalize(_ *pluginsdk.Context, ref pluginsdk.Ref) (pluginsdk.Ref, error) {
	if ref.Sub != "" && ref.Sub != "songid" {
		return pluginsdk.Ref{}, pluginsdk.Fail(pluginsdk.CodeUnsupported, "unsupported QQ Music resource")
	}
	id := strings.TrimSpace(ref.ID)
	if isSongMID(id) {
		return songRef(id), nil
	}
	if isSongNumber(id) {
		song, err := qqDetail(id)
		if err != nil {
			return pluginsdk.Ref{}, err
		}
		if isSongMID(song.MID) {
			data, err := json.Marshal(song)
			if err != nil {
				return pluginsdk.Ref{}, err
			}
			canonical := songRef(song.MID)
			canonical.ResolveData = string(data)
			return canonical, nil
		}
	}
	return pluginsdk.Ref{}, pluginsdk.Fail(pluginsdk.CodeNotFound, "invalid QQ Music song ID")
}

func matchSongLink(text string) (string, error) {
	raw := shareLink.FindString(text)
	if raw == "" {
		raw = "https://" + text
	}
	u, err := url.Parse(strings.TrimRight(raw, ".,!?;)]}"))
	if err != nil || u.User != nil {
		return "", nil
	}
	if isShortLink(u) {
		return shortLinkSongID(u)
	}
	return linkSongID(u), nil
}

func linkSongID(u *url.URL) string {
	switch strings.ToLower(u.Host) {
	case "y.qq.com", "i.y.qq.com":
	default:
		return ""
	}
	path := strings.TrimRight(u.Path, "/")
	if match := songPath.FindStringSubmatch(path); match != nil {
		return match[1]
	}
	if !sharePath.MatchString(path) {
		return ""
	}
	query := u.Query()
	for _, key := range []string{"songmid", "songMid", "songid", "songId", "id"} {
		if id := strings.TrimSpace(query.Get(key)); id != "" {
			return id
		}
	}
	return ""
}

func isShortLink(u *url.URL) bool {
	switch strings.ToLower(u.Host) {
	case "c6.y.qq.com":
		return u.Path == "/base/fcgi-bin/u" && u.Query().Get("__") != ""
	case "url.cn":
		return strings.Trim(u.Path, "/") != ""
	}
	return false
}

func shortLinkSongID(u *url.URL) (string, error) {
	var id string
	c := *client
	c.Jar = nil
	// 仅跟随短链之间的跳转，歌曲页直接从 Location 解析。
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		next := req.URL
		if next.User != nil || (next.Scheme != "https" && next.Scheme != "http") {
			return http.ErrUseLastResponse
		}
		if isShortLink(next) && len(via) < 10 { // net/http 默认跳转上限
			return nil
		}
		id = linkSongID(next)
		return http.ErrUseLastResponse
	}
	resp, err := c.Get(u.String())
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	return id, nil
}
