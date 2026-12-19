package main

import (
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"slices"
	"strings"

	"github.com/XiaoMengXinX/TuneweaveBot/pluginsdk"
)

type qqQuality struct {
	name, filename, ext string
	size                int64
	bitrate             int
}

func qqQualities(file qqFile, preferred string) []qqQuality {
	if file.MID == "" {
		return nil
	}
	levels := []qqQuality{
		{"hires", "RS01" + file.MID + ".flac", "flac", file.HiRes, 0},
		{"lossless", "F000" + file.MID + ".flac", "flac", file.Lossless, 0},
		{"high", "M800" + file.MID + ".mp3", "mp3", file.High, 320000},
		{"standard", "M500" + file.MID + ".mp3", "mp3", file.Standard, 128000},
	}
	preferred = strings.ToLower(strings.TrimSpace(preferred))
	start := 2 // 默认 high
	for i, level := range levels {
		if level.name == preferred {
			start = i
			break
		}
	}
	return slices.DeleteFunc(levels[start:], func(level qqQuality) bool { return level.size <= 0 })
}

type qqVKey struct {
	Result   int    `json:"result"`
	Filename string `json:"filename"`
	PURL     string `json:"purl"`
	VKey     string `json:"vkey"`
}

func qqAudioURL(item qqVKey) string {
	if item.Result != 0 || item.VKey == "" || item.PURL == "" {
		return ""
	}
	u, err := url.Parse(item.PURL)
	if err != nil || u.User != nil || strings.TrimPrefix(u.Path, "/") != item.Filename {
		return ""
	}
	if u.Host == "" && u.Scheme == "" {
		u.Host = "ws.stream.qqmusic.qq.com"
	}
	if !strings.HasSuffix(u.Host, ".stream.qqmusic.qq.com") || (u.Scheme != "" && u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	u.Scheme = "https"
	return u.String()
}

func qqResolveAudio(song *qqSong, track *pluginsdk.Track, cookie string) error {
	levels := qqQualities(song.File, cfg.Quality)
	if len(levels) == 0 {
		return &pluginsdk.NoAudio{Reason: "QQ音乐没有可用的音质"}
	}

	// 一次请求各档文件的播放权限，按配置顺序选择授权结果。
	filenames := make([]string, len(levels))
	mids := make([]string, len(levels))
	types := make([]int, len(levels))
	for i, level := range levels {
		filenames[i], mids[i], types[i] = level.filename, song.MID, song.Type
	}
	var guid [16]byte
	rand.Read(guid[:])
	var data struct {
		Items []qqVKey `json:"midurlinfo"`
	}
	err := qqRPC("music.vkey.GetVkey", "UrlGetVkey", map[string]any{
		"guid": hex.EncodeToString(guid[:]), "filename": filenames, "songmid": mids,
		"songtype": types, "loginflag": 1, "platform": "20",
	}, cookie, &data)
	if err != nil {
		return err
	}
	var code int
	for _, level := range levels {
		for _, item := range data.Items {
			if item.Filename != level.filename {
				continue
			}
			audio := qqAudioURL(item)
			if audio == "" {
				code = item.Result
				continue
			}
			track.AudioURL, track.Ext, track.Size = audio, level.ext, level.size
			track.BitRate = level.bitrate
			if track.BitRate == 0 && song.Interval > 0 {
				track.BitRate = int(level.size * 8 / int64(song.Interval))
			}
			return nil
		}
	}
	return &pluginsdk.NoAudio{Code: code, Reason: "QQ音乐未提供可播放的音源，请检查登录状态、账号权限和地区限制"}
}
