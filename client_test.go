package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/XiaoMengXinX/TuneweaveBot/pluginsdk"
)

func TestQQRequestErrors(t *testing.T) {
	req, _ := http.NewRequest(http.MethodGet, "https://example.com/?ticket=secret", nil)
	useMatcherTransport(t, func(*http.Request) (*http.Response, error) { return nil, context.DeadlineExceeded })
	if err := qqRequest(req, nil); !errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "secret") {
		t.Fatalf("request: %v", err)
	}
	useMatcherTransport(t, func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF))}, nil
	})
	if err := qqRequest(req, nil); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("read: %v", err)
	}
}

func TestQQSign(t *testing.T) {
	if qqSign([]byte("{}")) != "zzcf8e26805gyafigxmxjehoe02mvsjjgtwzw6f1a05f9" {
		t.Error("unexpected musics.fcg signature")
	}
}

func TestQQRequestRejectsRedirect(t *testing.T) {
	host := qqTestHost(t, nil)
	calls := 0
	host.Transport = qqTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || r.URL.Host != "u.y.qq.com" {
			t.Fatal("signed POST redirected")
		}
		return &http.Response{
			StatusCode: http.StatusTemporaryRedirect,
			Header:     http.Header{"Location": {"https://other.invalid/"}},
		}, nil
	})
	cfg.Cookie = "uin=42; qqmusic_key=test"
	_, _, err := (provider{}).Search(&pluginsdk.Context{}, "song", 2, 0)
	if err == nil || strings.Contains(err.Error(), "test") || strings.Contains(err.Error(), "sign=") {
		t.Fatal("expected sanitized redirect error")
	}
}

func TestQQSearchRateLimited(t *testing.T) {
	qqTestHost(t, func(*http.Request) string {
		return `{"code":0,"req":{"code":2001,"message":"请求频繁","data":{}}}`
	})
	_, _, err := (provider{}).Search(&pluginsdk.Context{}, "song", 2, 0)
	if e, ok := errors.AsType[*pluginsdk.Error](err); !ok || e.Code != pluginsdk.CodeRateLimited || !strings.Contains(e.Message, "2001 请求频繁") {
		t.Fatal("expected a search limit error")
	}
}
