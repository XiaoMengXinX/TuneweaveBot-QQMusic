package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/XiaoMengXinX/TuneweaveBot/pluginsdk"
)

const matcherMID = "002qU5aY3Qu24y"

type matcherTransport func(*http.Request) (*http.Response, error)

func (f matcherTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func useMatcherTransport(t *testing.T, transport matcherTransport) {
	t.Helper()
	previous := client
	client = &http.Client{Transport: transport}
	t.Cleanup(func() { client = previous })
}

func TestMatchQQMusicSong(t *testing.T) {
	useMatcherTransport(t, func(req *http.Request) (*http.Response, error) {
		t.Fatalf("unexpected request to %s", req.URL)
		return nil, nil
	})
	for _, text := range []string{
		matcherMID,
		"QQ: " + matcherMID,
		"qqmusic:" + matcherMID,
		"tencent:" + matcherMID,
		"https://y.qq.com/n/ryqq/songDetail/" + matcherMID,
		"分享歌曲「https://y.qq.com/song/" + matcherMID + "」",
		"分享歌曲《歌名》 (https://y.qq.com/n/ryqq_v2/songDetail/" + matcherMID + "?ADTAG=h5)。",
		"http://Y.QQ.COM/n/ryqq/song/" + matcherMID + "/#play",
		"https://y.qq.com/n/yqq/song/" + matcherMID + ".html",
		"y.qq.com/song/" + matcherMID,
		"https://i.y.qq.com/n2/m/share/details/playsong.html?songid=12345&songmid=" + matcherMID,
		"https://y.qq.com/n3/other/pages/details/song.html?songMid=" + matcherMID,
	} {
		got, err := (provider{}).Match(nil, text)
		if err != nil || got == nil || *got != songRef(matcherMID) {
			t.Errorf("Match(%q) = %+v, %v", text, got, err)
		}
	}
	for _, text := range []string{
		"12345", "qq:12345",
		"https://y.qq.com/n/ryqq_v2/songDetail/12345",
		"https://i.y.qq.com/v8/playsong.html?songid=12345",
		"https://i.y.qq.com/n2/m/share/details/playsong/index.html?songId=12345",
		"https://y.qq.com/song?id=12345",
	} {
		got, err := (provider{}).Match(nil, text)
		if err != nil || got == nil || got.Provider != providerName || got.ID != "12345" || got.Sub != "songid" {
			t.Errorf("Match(%q) = %+v, %v", text, got, err)
		}
	}
}

func TestMatchQQMusicRejectsUnrelatedInput(t *testing.T) {
	useMatcherTransport(t, func(req *http.Request) (*http.Response, error) {
		t.Fatalf("unexpected request to %s", req.URL)
		return nil, nil
	})
	for _, text := range []string{
		"", "1984", "0", "00000", "-12345", "music2026", "ne:12345", "qq:bad/id",
		"https://music.163.com/song?id=12345",
		"https://music.163.com/song?id=12345&next=https://y.qq.com/song/12345",
		"https://y.qq.com.example.com/song/12345",
		"https://noty.qq.com/song/12345",
		"https://example.com@y.qq.com/song/12345",
		"https://y.qq.com/n/ryqq_v2/albumDetail/11078709?id=11078709",
		"https://i.y.qq.com/n2/m/share/details/album.html?id=12345",
		"https://y.qq.com/n/ryqq/playlist/12345?songid=12345",
		"https://y.qq.com/n/ryqq/singer/" + matcherMID,
		"https://y.qq.com/?id=12345",
		"https://y.qq.com/song/%2F12345",
		"https://c6.y.qq.com.example.com/base/fcgi-bin/u?__=test",
		"https://c6.y.qq.com:8443/base/fcgi-bin/u?__=test",
		"https://c6.y.qq.com/other?id=12345",
	} {
		if got, err := (provider{}).Match(nil, text); err != nil || got != nil {
			t.Errorf("Match(%q) = %+v, %v", text, got, err)
		}
	}
}

func TestQQMusicShortLink(t *testing.T) {
	const short = "https://c6.y.qq.com/base/fcgi-bin/u?__=test"
	for _, tc := range []struct {
		location string
		want     string
	}{
		{"//i.y.qq.com/n2/m/share/details/playsong.html?songmid=" + matcherMID, matcherMID},
		{"https://y.qq.com/n/ryqq_v2/songDetail/12345", "12345"},
		{"https://i.y.qq.com/n2/m/share/details/album.html?albumId=11078709", ""},
		{"https://music.163.com/song?id=12345", ""},
		{"https://y.qq.com.example.com/song/12345", ""},
	} {
		t.Run(tc.location, func(t *testing.T) {
			useMatcherTransport(t, func(req *http.Request) (*http.Response, error) {
				location := tc.location
				switch req.URL.String() {
				case "https://url.cn/test":
					location = short
				case short:
				default:
					t.Fatalf("unexpected redirect to %s", req.URL)
				}
				return &http.Response{
					StatusCode: http.StatusFound,
					Header:     http.Header{"Location": {location}},
					Body:       http.NoBody,
				}, nil
			})
			got, err := (provider{}).Match(nil, "分享歌曲 https://url.cn/test。")
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "" {
				if got != nil {
					t.Errorf("unexpected match %+v", got)
				}
			} else if got == nil || got.ID != tc.want {
				t.Errorf("got %+v, want %q", got, tc.want)
			}
		})
	}
}

func TestCanonicalizeQQMusic(t *testing.T) {
	const page = "https://y.qq.com/n/ryqq_v2/songDetail/" + matcherMID
	want := pluginsdk.Ref{Provider: providerName, ID: matcherMID, PageURL: page, ShareText: page}
	useMatcherTransport(t, func(req *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(req.Body)
		if !strings.Contains(string(body), `"song_id":12345`) {
			t.Fatalf("unexpected lookup %s", req.URL)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"code":0,"req":{"code":0,"data":{"track_info":{"id":12345,"mid":"` + matcherMID + `"}}}}`)),
		}, nil
	})
	for _, ref := range []pluginsdk.Ref{
		{Provider: providerName, ID: matcherMID},
		{ID: "12345", Sub: "songid", PageURL: "https://y.qq.com/song/12345"},
		{Provider: providerName, ID: "12345"},
		want,
	} {
		got, err := (provider{}).Canonicalize(nil, ref)
		if ref.ID == "12345" {
			var song qqSong
			if json.Unmarshal([]byte(got.ResolveData), &song) != nil || song.ID != 12345 || song.MID != matcherMID {
				t.Error("missing or incorrect canonical song data")
			}
			got.ResolveData = ""
		}
		if err != nil || got != want {
			t.Errorf("Canonicalize(%+v) = %+v, %v", ref, got, err)
		}
	}
	for _, ref := range []pluginsdk.Ref{
		{}, {ID: "0"}, {ID: "-123"}, {ID: "not-a-mid"}, {ID: "ne:12345"}, {ID: "12345", Sub: "album"},
	} {
		if _, err := (provider{}).Canonicalize(nil, ref); err == nil {
			t.Errorf("Canonicalize accepted %+v", ref)
		}
	}
}
