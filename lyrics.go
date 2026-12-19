package main

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/XiaoMengXinX/TuneweaveBot/pluginsdk"
)

func (p provider) Lyrics(c *pluginsdk.Context, ref pluginsdk.Ref) (*pluginsdk.Lyric, error) {
	summary, err := p.Metadata(c, ref)
	if err != nil {
		return nil, err
	}
	const endpoint = "https://c.y.qq.com/lyric/fcgi-bin/fcg_query_lyric_new.fcg?format=json&nobase64=1&platform=yqq&g_tk=5381&songmid="
	req, err := http.NewRequest(http.MethodGet, endpoint+url.QueryEscape(summary.ID), nil)
	if err != nil {
		return nil, err
	}
	var result struct {
		Code    int    `json:"code"`
		RetCode int    `json:"retcode"`
		Lyric   string `json:"lyric"`
	}
	if err := qqRequest(req, &result); err != nil {
		return nil, err
	}
	if result.Code != 0 || result.RetCode != 0 || strings.TrimSpace(result.Lyric) == "" {
		return nil, pluginsdk.Fail(pluginsdk.CodeNotFound, "QQ音乐未找到歌词")
	}
	return &pluginsdk.Lyric{
		LRC: result.Lyric, Title: summary.Title, Artists: summary.Artists, Album: summary.Album,
	}, nil
}
