package main

type qqSong struct {
	ID       int64      `json:"id"`
	MID      string     `json:"mid"`
	Type     int        `json:"type"`
	Title    string     `json:"title"`
	Name     string     `json:"name"`
	Singers  []qqSinger `json:"singer"`
	Interval int        `json:"interval"`
	Date     string     `json:"time_public"`
	Track    int        `json:"index_album"`
	Disc     int        `json:"index_cd"`
	VS       []string   `json:"vs"`
	File     qqFile     `json:"file"`
	Album    struct {
		MID   string `json:"mid"`
		Title string `json:"title"`
		Name  string `json:"name"`
		Date  string `json:"time_public"`
	} `json:"album"`
}

type qqSinger struct {
	Name string `json:"name"`
}

type qqFile struct {
	MID      string `json:"media_mid"`
	HiRes    int64  `json:"size_hires"`
	Lossless int64  `json:"size_flac"`
	High     int64  `json:"size_320mp3"`
	Standard int64  `json:"size_128mp3"`
}

type qqSearchResult struct {
	Meta struct {
		Sum int `json:"sum"`
	} `json:"meta"`
	Body struct {
		Song struct {
			List []qqSong `json:"list"`
		} `json:"song"`
	} `json:"body"`
}
