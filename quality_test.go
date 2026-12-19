package main

import "testing"

func TestQQQualityCeiling(t *testing.T) {
	file := qqFile{MID: "media", HiRes: 4, Lossless: 3, High: 2, Standard: 1}
	if levels := qqQualities(file, ""); len(levels) == 0 || levels[0].name != "hires" {
		t.Errorf("expected hires by default, got %v", levels)
	}
	for i, q := range []string{"hires", "lossless", "high", "standard"} {
		levels := qqQualities(file, q)
		if len(levels) != 4-i || levels[0].name != q || levels[len(levels)-1].name != "standard" {
			t.Errorf("wrong quality order for %s", q)
		}
	}
	file.Standard = 0
	if len(qqQualities(file, "standard")) != 0 {
		t.Error("unexpected upgrade from standard")
	}
}

func TestQQRejectInvalidAudio(t *testing.T) {
	const name = "M500media.mp3"
	for _, v := range []qqVKey{
		{Filename: name, PURL: name},
		{Filename: name, PURL: name, VKey: "test", Result: 104003},
		{Filename: name, PURL: "M500media.mgg", VKey: "test"},
		{Filename: name, PURL: "L400media.m4a", VKey: "test"},
		{Filename: name, PURL: "https://other.invalid/" + name, VKey: "test"},
	} {
		if qqAudioURL(v) != "" {
			t.Error("accepted unauthorized, mismatched or foreign media")
		}
	}
}
