package lobby

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

type fakeChannelTransport func(*http.Request) (*http.Response, error)

func (f fakeChannelTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestChannelProductionDefaults(t *testing.T) {
	for _, env := range []map[string]string{
		{},
		{"WX_APP_ID": "id"},
		{"WX_APP_ID": "id", "WX_APP_SECRET": "test", "GAME_PAY_MODE": "sandbox"},
		{"GAME_AUTH_MODE": "sandbox"},
		{"GAME_AD_MODE": "invalid"},
	} {
		if _, err := ChannelConfig("production", func(k string) string { return env[k] }); err == nil {
			t.Fatal("unsafe config accepted")
		}
	}
	if _, err := ChannelConfig("prodution", func(string) string { return "" }); err == nil {
		t.Fatal("typo accepted")
	}
	if c, err := ChannelConfig("development", func(string) string { return "" }); err != nil || c.Auth != nil || c.BlockAds {
		t.Fatal("local sandbox failed")
	}
}

func TestVerifiedLoginAndEconomyGuards(t *testing.T) {
	env := map[string]string{"WX_APP_ID": "wx-id", "WX_APP_SECRET": "test", "TT_APP_ID": "tt-id", "TT_APP_SECRET": "test", "STEAM_APP_ID": "480", "STEAM_APP_SECRET": "test"}
	ch, err := ChannelConfig("production", func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	v := ch.Auth.(*channelVerifier)
	calls := 0
	v.client.Transport = fakeChannelTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "GET" || req.URL.Scheme != "https" {
			t.Fatal("unexpected protocol")
		}
		q := req.URL.Query()
		body := ""
		switch req.URL.Host + req.URL.Path {
		case "api.weixin.qq.com/sns/jscode2session":
			if q.Get("secret") != "test" || q.Get("grant_type") != "authorization_code" || q.Get("appid") != "wx-id" {
				t.Fatal("bad wx params")
			}
			switch q.Get("js_code") {
			case "first+&", "next":
				body = `{"openid":"shared","session_key":"private"}`
			case "deny":
				body = `{"openid":"shared","session_key":"private","errcode":40029}`
			case "huge":
				body = strings.Repeat(" ", 65536) + `{"openid":"shared","session_key":"private"}`
			case "redirect":
				return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://example.invalid"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
			default:
				body = `{}`
			}
		case "minigame.zijieapi.com/mgplatform/api/apps/jscode2session":
			if q.Get("code") != "tt-code" || q.Get("appid") != "tt-id" || q.Get("secret") != "test" {
				t.Fatal("bad tt params")
			}
			body = `{"error":0,"openid":"shared","session_key":"private"}`
		case "partner.steam-api.com/ISteamUserAuth/AuthenticateUserTicket/v1/":
			if q.Get("ticket") != "aabb" || q.Get("identity") != "linghu-lobby" || q.Get("key") != "test" || q.Get("appid") != "480" {
				t.Fatal("bad steam params")
			}
			body = `{"response":{"params":{"result":"OK","steamid":"76561198000000001"}}}`
		default:
			t.Fatal("unexpected channel endpoint")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	cfg := Config{Channels: ch, StateFile: filepath.Join(t.TempDir(), "profile.json")}
	s, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	login := func(platform, ticket string, status int) string {
		data, _ := json.Marshal(map[string]string{"platform": platform, "channel_ticket": ticket, "user_id": "forged"})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(string(data))))
		if rec.Code != status || strings.Contains(rec.Body.String(), "private") || strings.Contains(rec.Body.String(), "forged") {
			t.Fatalf("unexpected login response for %s, status %d", platform, rec.Code)
		}
		var result struct {
			Token     string
			Profile   UserProfile
			Verified  bool  `json:"verified_channel"`
			ExpiresAt int64 `json:"expires_at"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if status == 200 && (!result.Verified || result.ExpiresAt <= 0 || rec.Header().Get("Cache-Control") != "no-store" || result.Token == "" || result.Profile.JadeBalance != 0 || !strings.HasPrefix(result.Profile.UserID, "ch_")) {
			t.Fatal("invalid verified profile")
		}
		return result.Profile.UserID
	}
	// Wrong builds and sandbox hosts reject real codes before calling any provider.
	for _, verify := range []bool{false, true} {
		appID, handler := "wrong", h
		if !verify {
			local, e := NewService(Config{})
			if e != nil {
				t.Fatal(e)
			}
			handler, appID = local.Handler(), "wx-id"
		}
		data, _ := json.Marshal(map[string]string{"platform": "minigame_wechat", "channel_ticket": "first+&", "channel_app_id": appID})
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(string(data))))
		if rec.Code != http.StatusUnauthorized || calls != 0 {
			t.Fatal("channel binding bypassed")
		}
	}
	wx := login("minigame_wechat", "first+&", 200)
	login("minigame_wechat", "first+&", 401)
	login("pc_steam", "invalid", 401)
	login("unknown", "", 401)
	if calls != 1 {
		t.Fatal("unexpected outbound requests")
	}
	if wx != login("minigame_wechat", "next", 200) || wx == login("minigame_douyin", "tt-code", 200) {
		t.Fatal("namespace failure")
	}
	login("pc_steam", "AABB", 200)
	if _, err := v.Exchange(context.Background(), "pc_steam", "aabb"); err == nil {
		t.Fatal("case variant replayed")
	}
	for _, bad := range []string{"deny", "malformed", "huge", "redirect"} {
		login("minigame_wechat", bad, 401)
	}
	for _, route := range []string{"ads/reward", "shop/purchase", "wardrobe/copy_outfit", "pass/unlock"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/"+route, nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatal(route)
		}
	}
	if _, err := NewService(cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := NewService(Config{StateFile: cfg.StateFile}); err == nil {
		t.Fatal("sandbox accepted verified state")
	}
}
