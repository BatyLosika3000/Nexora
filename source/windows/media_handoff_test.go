package main

import (
	"encoding/json"
	"testing"
)

func TestVideoTimePreservesURL(t *testing.T) {
	for _, url := range []string{"https://example.org/a", "https://example.org/watch?token=x%23z#/video/2", "https://example.org/watch#t=4"} {
		for _, tc := range []struct {
			n    string
			want int64
		}{{"0", 0}, {"87", 87}, {"604800", 604800}} {
			raw := url + "#phonebridge-media-v1=" + tc.n
			got, p := splitVideoTime(raw)
			if got != url || p == nil || *p != tc.want {
				t.Fatal(got, p)
			}
			b, _ := json.Marshal(DropOffer{Kind: "link", URL: got, VideoTime: p})
			var offer DropOffer
			if json.Unmarshal(b, &offer) != nil || offer.VideoTime == nil || *offer.VideoTime != tc.want || offer.URL != url {
				t.Fatal("wire", string(b))
			}
		}
	}
	for _, raw := range []string{"https://example.org/#phonebridge-media-v1=-1", "https://example.org/#phonebridge-media-v1=604801", "https://example.org/#phonebridge-media-v1=001", "https://example.org/#phonebridge-media-v1=10&x=y", "https://example.org/#x"} {
		if u, p := splitVideoTime(raw); u != raw || p != nil {
			t.Fatal(raw)
		}
	}
}
