// QQ音乐接口与音质映射参考 liuran001/MusicBot-Go 的 plugins/qqmusic (GPL-3.0)。
package main

import (
	"cmp"
	"strings"

	"github.com/XiaoMengXinX/TuneweaveBot/pluginsdk"
)

func qqSummary(song *qqSong) pluginsdk.TrackSummary {
	return pluginsdk.TrackSummary{
		Ref:        songRef(song.MID),
		Title:      cmp.Or(song.Title, song.Name),
		Artists:    qqArtists(song.Singers),
		Album:      cmp.Or(song.Album.Title, song.Album.Name),
		DurationMS: song.Interval * 1000,
	}
}

func (provider) Metadata(_ *pluginsdk.Context, ref pluginsdk.Ref) (*pluginsdk.TrackSummary, error) {
	song, err := resolveDetail(ref)
	if err != nil {
		return nil, err
	}
	summary := qqSummary(song)
	return &summary, nil
}

func (provider) Resolve(c *pluginsdk.Context, ref pluginsdk.Ref) (*pluginsdk.Track, error) {
	song, err := resolveDetail(ref)
	if err != nil {
		return nil, err
	}
	summary := qqSummary(song)
	track := &pluginsdk.Track{
		Ref:          summary.Ref,
		Title:        summary.Title,
		Artists:      summary.Artists,
		Album:        summary.Album,
		DurationMS:   summary.DurationMS,
		ProviderName: displayName,
		PageURL:      summary.PageURL,
		ShareText:    summary.ShareText,
		CoverURL:     qqCover(song),
		TagFormat:    pluginsdk.TagFormatID3,
		TagPayload:   qqTags(song, summary),
	}
	track.URL = ref.URL
	cookie, err := activeCookie(c)
	if err != nil {
		return nil, err
	}
	return track, qqResolveAudio(song, track, cookie)
}

func (provider) Search(c *pluginsdk.Context, keyword string, limit, offset int) ([]pluginsdk.TrackSummary, int, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" || limit <= 0 || offset < 0 {
		return nil, 0, pluginsdk.Fail(pluginsdk.CodeInvalidRequest, "invalid QQ Music search")
	}
	cookie, err := activeCookie(c)
	if err != nil {
		return nil, 0, err
	}
	// SDK 的 offset 可能落在 QQ 音乐分页中间，此时从下一页补齐。
	page, skip := offset/limit+1, offset%limit
	var items []pluginsdk.TrackSummary
	for {
		var data qqSearchResult
		err := qqRPC("music.search.SearchCgiService", "DoSearchForQQMusicDesktop", map[string]any{
			"query": keyword, "page_num": page, "num_per_page": limit, "search_type": 0, "grp": 1,
		}, cookie, &data)
		if err != nil {
			return nil, 0, err
		}
		songs := data.Body.Song.List
		for i := skip; i < len(songs) && len(items) < limit; i++ {
			if songs[i].MID != "" {
				items = append(items, qqSummary(&songs[i]))
			}
		}
		if skip == 0 || len(songs) < limit || page*limit >= data.Meta.Sum {
			return items, data.Meta.Sum, nil
		}
		page++
		skip = 0
	}
}

func qqArtists(singers []qqSinger) []string {
	names := make([]string, 0, len(singers))
	for _, singer := range singers {
		if name := strings.TrimSpace(singer.Name); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// qqCover 返回封面地址。专辑原图可达数千像素，CDN 按 R<宽>x<高> 缩小且不放大，
// 取 1200 像素以内。
func qqCover(song *qqSong) string {
	if song.Album.MID != "" {
		return "https://y.gtimg.cn/music/photo_new/T002R1200x1200M000" + song.Album.MID + ".jpg"
	}
	if len(song.VS) > 1 && song.VS[1] != "" {
		return "https://y.qq.com/music/photo_new/T062M000" + song.VS[1] + ".jpg"
	}
	return ""
}

func qqTags(song *qqSong, summary pluginsdk.TrackSummary) pluginsdk.Tags {
	return pluginsdk.Tags{
		Title: summary.Title, Artists: summary.Artists, Album: summary.Album,
		Date: cmp.Or(song.Date, song.Album.Date), TrackNumber: song.Track, DiscNumber: cmp.Or(song.Disc, 1),
	}
}
