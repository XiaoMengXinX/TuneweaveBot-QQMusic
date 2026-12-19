package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/XiaoMengXinX/TuneweaveBot/pluginsdk"
	"github.com/XiaoMengXinX/TuneweaveBot/pluginsdk/plugintest"
)

type qqTransport func(*http.Request) (*http.Response, error)

func (f qqTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func qqTestHost(t *testing.T, respond func(*http.Request) string) *plugintest.Host {
	t.Helper()
	oldClient, oldConfig := client, cfg
	t.Cleanup(func() { client, cfg = oldClient, oldConfig })
	host := plugintest.New(t)
	client = pluginsdk.NewHTTPClient()
	cfg.Cookie, cfg.Quality = "", "high"
	host.Transport = qqTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" || (r.URL.Host != "u.y.qq.com" && r.URL.Host != "c.y.qq.com") {
			t.Fatal("unexpected API host")
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(respond(r)))}, nil
	})
	return host
}

const qqTestDetail = `{"code":0,"req":{"code":0,"data":{"track_info":{
	"id":12345,"mid":"003TestSongMID","title":"Title (Live)","name":"Title","interval":120,
	"singer":[{"name":" A "},{"name":" "},{"name":"B"}],
	"album":{"name":"Album","mid":"album","time_public":"2020-01-02"},
	"index_album":3,"index_cd":0,
	"file":{"media_mid":"media","size_flac":24000000,"size_320mp3":4800000,"size_128mp3":1920000}
}}}}`

func TestQQPublicSearchOffset(t *testing.T) {
	calls := 0
	qqTestHost(t, func(r *http.Request) string {
		calls++
		var body struct {
			Comm struct{ Authst string }
			Req  struct {
				Method string
				Param  struct {
					Query string
					Page  int `json:"page_num"`
					Limit int `json:"num_per_page"`
				}
			}
		}
		if r.URL.Path != "/cgi-bin/musicu.fcg" || r.Header.Get("Cookie") != "" ||
			json.NewDecoder(r.Body).Decode(&body) != nil || body.Comm.Authst != "" {
			t.Fatal("expected public desktop search")
		}
		p := body.Req.Param
		if body.Req.Method != "DoSearchForQQMusicDesktop" || p.Query != "test" || p.Page != calls+1 || p.Limit != 2 {
			t.Fatal("unexpected search request")
		}
		if calls == 1 {
			return `{"code":0,"req":{"code":0,"data":{"meta":{"sum":5},"body":{"song":{"list":[{"mid":"C"},{"mid":"D","name":"four"}]}}}}}`
		}
		return `{"code":0,"req":{"code":0,"data":{"meta":{"sum":5},"body":{"song":{"list":[{"mid":"E","title":"five"}]}}}}}`
	})
	items, total, err := (provider{}).Search(&pluginsdk.Context{}, " test ", 2, 3)
	if err != nil || total != 5 || len(items) != 2 || items[0].Ref != songRef("D") ||
		items[0].Title != "four" || items[1].Title != "five" {
		t.Fatalf("search returned %d of %d: %v", len(items), total, err)
	}
}

func TestQQLyricsAndMetadata(t *testing.T) {
	qqTestHost(t, func(r *http.Request) string {
		if r.Header.Get("Cookie") != "" {
			t.Fatal("unexpected credential in public request")
		}
		if r.URL.Host == "u.y.qq.com" {
			return qqTestDetail
		}
		q := r.URL.Query()
		if q.Get("songmid") != "003TestSongMID" || q.Get("nobase64") != "1" {
			t.Fatal("unexpected lyric request")
		}
		return `{"code":0,"retcode":0,"lyric":"[00:01.00]hello\n"}`
	})
	cfg.Cookie = "uin=42; qqmusic_key=test"
	p := provider{}
	ref := songRef("003TestSongMID")
	l, err := p.Lyrics(nil, ref)
	if err != nil || l.LRC != "[00:01.00]hello\n" || l.Title != "Title (Live)" || l.Album != "Album" ||
		!slices.Equal(l.Artists, []string{"A", "B"}) {
		t.Fatalf("unexpected lyric or metadata: %v", err)
	}
	_, err = p.Metadata(nil, songRef("other"))
	if e, ok := errors.AsType[*pluginsdk.Error](err); !ok || e.Code != pluginsdk.CodeNotFound {
		t.Fatal("accepted metadata for a different song")
	}
}

func TestQQResolveNumericDetail(t *testing.T) {
	p := provider{}
	want := songRef("003TestSongMID")
	qqTestHost(t, func(*http.Request) string { return qqTestDetail })
	ref, err := p.Canonicalize(nil, pluginsdk.Ref{ID: "12345", Sub: "songid"})
	if err != nil {
		t.Fatal(err)
	}

	qqTestHost(t, func(r *http.Request) string {
		var body struct{ Req struct{ Method string } }
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Req.Method != "UrlGetVkey" {
			t.Fatal("expected only a vkey request after canonicalization")
		}
		return `{"code":0,"req":{"code":0,"data":{"midurlinfo":[
			{"filename":"M800media.mp3","vkey":"ok","purl":"M800media.mp3"}
		]}}}`
	})
	summary, err := p.Metadata(nil, ref)
	if err != nil || summary.Ref != want || summary.Title != "Title (Live)" {
		t.Fatalf("unexpected summary: %+v, %v", summary, err)
	}
	track, err := p.Resolve(nil, ref)
	if err != nil || track.Ref != want || track.Title != summary.Title || track.AudioURL == "" {
		t.Fatalf("unexpected track: %+v, %v", track, err)
	}
}

func TestQQDetailFallback(t *testing.T) {
	qqTestHost(t, func(*http.Request) string { return qqTestDetail })
	want := songRef("003TestSongMID")
	for _, data := range []string{"", "{", `{"mid":"002qU5aY3Qu24y","title":"Other"}`} {
		ref := want
		ref.ResolveData = data
		summary, err := (provider{}).Metadata(nil, ref)
		if err != nil || summary.Ref != want || summary.Title != "Title (Live)" {
			t.Fatalf("unexpected metadata for ResolveData %q: %+v, %v", data, summary, err)
		}
	}
}

func TestQQResolveFallbackAndTags(t *testing.T) {
	calls := 0
	qqTestHost(t, func(r *http.Request) string {
		calls++
		if calls == 1 {
			return qqTestDetail
		}
		var body struct {
			Req struct {
				Method string
				Param  struct {
					Filename, SongMID []string
					SongType          []int
				}
			}
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Req.Method != "UrlGetVkey" {
			t.Fatal("expected a vkey request")
		}
		p := body.Req.Param
		if !slices.Equal(p.Filename, []string{"F000media.flac", "M800media.mp3", "M500media.mp3"}) ||
			!slices.Equal(p.SongMID, []string{"003TestSongMID", "003TestSongMID", "003TestSongMID"}) || len(p.SongType) != 3 {
			t.Fatal("incorrect quality candidates")
		}
		return `{"code":0,"req":{"code":0,"data":{"midurlinfo":[
			{"filename":"M500media.mp3","vkey":"ok","purl":"M500media.mp3"},
			{"filename":"F000media.flac","result":104003},
			{"filename":"M800media.mp3","vkey":"ok","purl":"M800media.mp3?test=1"}
		]}}}`
	})
	cfg.Quality = "hires"
	tr, err := (provider{}).Resolve(nil, songRef("003TestSongMID"))
	if err != nil || calls != 2 || tr.Ext != "mp3" || tr.Size != 4800000 || tr.BitRate != 320000 ||
		tr.AudioURL != "https://ws.stream.qqmusic.qq.com/M800media.mp3?test=1" {
		t.Fatalf("expected highest authorized quality: %v", err)
	}
	tags, ok := tr.TagPayload.(pluginsdk.Tags)
	if !ok || tr.TagFormat != pluginsdk.TagFormatID3 || tags.Title != "Title (Live)" ||
		!slices.Equal(tags.Artists, []string{"A", "B"}) || tags.Album != "Album" ||
		tags.Date != "2020-01-02" || tags.TrackNumber != 3 || tags.DiscNumber != 1 ||
		tr.DurationMS != 120000 || tr.CoverURL != "https://y.gtimg.cn/music/photo_new/T002M000album.jpg" {
		t.Fatal("incomplete track tags or artwork")
	}
}

func TestQQResolveNoAudio(t *testing.T) {
	calls := 0
	qqTestHost(t, func(r *http.Request) string {
		calls++
		if calls == 1 {
			return qqTestDetail
		}
		if calls > 2 || r.Header.Get("Cookie") != cfg.Cookie {
			t.Fatal("unexpected account change or retry")
		}
		return `{"code":0,"req":{"code":0,"data":{"midurlinfo":[
			{"filename":"M500media.mp3","result":104003}
		]}}}`
	})
	cfg.Cookie, cfg.Quality = "uin=42; qqmusic_key=test", "standard"
	tr, err := (provider{}).Resolve(nil, songRef("003TestSongMID"))
	denied, ok := errors.AsType[*pluginsdk.NoAudio](err)
	if !ok || denied.Code != 104003 || denied.Reason == "" || tr == nil || tr.Title != "Title (Live)" || tr.AudioURL != "" {
		t.Fatal("expected metadata and NoAudio")
	}
}
