package main

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"strings"
)

// QQ音乐 musics.fcg 请求签名，移植自 liuran001/MusicBot-Go 的 plugins/qqmusic/sign.go (GPL-3.0)。
func qqSign(body []byte) string {
	sum := sha1.Sum(body)
	h := hex.EncodeToString(sum[:])
	prefix := []byte{h[23], h[14], h[6], h[36], h[16], h[7], h[19]}
	suffix := []byte{h[16], h[1], h[32], h[12], h[19], h[27], h[8], h[5]}
	mask := [...]byte{
		89, 39, 179, 150, 218, 82, 58, 252, 177, 52,
		186, 123, 120, 64, 242, 133, 143, 161, 121, 179,
	}
	for i, b := range mask {
		sum[i] ^= b
	}
	middle := base64.RawStdEncoding.EncodeToString(sum[:])
	middle = strings.NewReplacer("/", "", "+", "").Replace(middle)
	return "zzc" + string(prefix) + strings.ToLower(middle) + string(suffix)
}
