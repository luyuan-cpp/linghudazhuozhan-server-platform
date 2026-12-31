package lobby

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SessionVerifier returns a stable, server-derived account ID. No channel
// secrets, short-lived codes or session keys enter user profiles or logs.
type SessionVerifier interface {
	Exchange(context.Context, string, string) (string, error)
}

type Channels struct {
	Auth           SessionVerifier // nil only for sandbox
	BlockPurchases bool
	BlockAds       bool
	apps           map[string]channelApp
}

func ChannelConfig(env string, get func(string) string) (Channels, error) {
	switch env {
	case "", "development", "test", "local", "sandbox", "production":
	default:
		return Channels{}, errors.New("unrecognized LH_ENV")
	}
	prod := env == "production"
	var flags [3]bool
	for i, name := range []string{"GAME_AUTH_MODE", "GAME_PAY_MODE", "GAME_AD_MODE"} {
		mode := strings.TrimSpace(get(name))
		if mode == "" {
			flags[i] = prod
		} else if mode == "prod" {
			flags[i] = true
		} else if mode != "sandbox" || prod {
			return Channels{}, fmt.Errorf("invalid or unsafe %s", name)
		}
	}
	if flags[0] && !(flags[1] && flags[2]) {
		return Channels{}, errors.New("real accounts cannot use sandbox purchases or ads")
	}
	ch := Channels{BlockPurchases: flags[1], BlockAds: flags[2]}
	if !flags[0] {
		return ch, nil
	}
	v := &channelVerifier{
		apps:   make(map[string]channelApp),
		seen:   make(map[[32]byte]time.Time),
		client: &http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
	for key, prefix := range map[string]string{"minigame_wechat": "WX", "minigame_douyin": "TT", "pc_steam": "STEAM"} {
		id := strings.TrimSpace(get(prefix + "_APP_ID"))
		secret := strings.TrimSpace(get(prefix + "_APP_SECRET"))
		if id == "" && secret == "" {
			continue
		}
		if id == "" || secret == "" {
			return Channels{}, fmt.Errorf("incomplete %s credentials", prefix)
		}
		if prefix == "STEAM" {
			n, err := strconv.ParseUint(id, 10, 32)
			if err != nil || n == 0 {
				return Channels{}, errors.New("invalid STEAM_APP_ID")
			}
		}
		v.apps[key] = channelApp{id, secret}
	}
	if len(v.apps) == 0 {
		return Channels{}, errors.New("prod login requires at least one configured channel")
	}
	ch.Auth = v
	ch.apps = v.apps
	return ch, nil
}

type channelApp struct{ id, secret string }
type channelVerifier struct {
	apps   map[string]channelApp
	client *http.Client
	mu     sync.Mutex
	seen   map[[32]byte]time.Time
}

var errTicket = errors.New("channel login unavailable or invalid ticket")

func (v *channelVerifier) reserve(key [32]byte, now time.Time) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.seen[key].After(now) {
		return false
	}
	if len(v.seen) >= 8192 {
		for k, expiry := range v.seen {
			if !expiry.After(now) {
				delete(v.seen, k)
			}
		}
		if len(v.seen) >= 8192 {
			return false
		}
	}
	v.seen[key] = now.Add(10 * time.Minute)
	return true
}

func (v *channelVerifier) Exchange(ctx context.Context, platform, code string) (string, error) {
	app, ok := v.apps[platform]
	if !ok || len(code) == 0 || len(code) > 8192 || code != strings.TrimSpace(code) {
		return "", errTicket
	}
	query := url.Values{"appid": {app.id}}
	var endpoint string
	switch platform {
	case "minigame_wechat":
		endpoint = "https://api.weixin.qq.com/sns/jscode2session"
		query.Set("js_code", code)
		query.Set("grant_type", "authorization_code")
		query.Set("secret", app.secret)
	case "minigame_douyin":
		endpoint = "https://minigame.zijieapi.com/mgplatform/api/apps/jscode2session"
		query.Set("code", code)
		query.Set("secret", app.secret)
	case "pc_steam":
		if _, err := hex.DecodeString(code); err != nil {
			return "", errTicket
		}
		code = strings.ToLower(code)
		endpoint = "https://partner.steam-api.com/ISteamUserAuth/AuthenticateUserTicket/v1/"
		query.Set("identity", "linghu-lobby")
		query.Set("ticket", code)
		query.Set("key", app.secret)
	default:
		return "", errTicket
	}
	if !v.reserve(sha256.Sum256([]byte(platform+"\x00"+code)), time.Now()) {
		return "", errTicket
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+query.Encode(), nil)
	if err != nil {
		return "", errTicket
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	resp, err := v.client.Do(req)
	if err != nil {
		return "", errTicket
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", errTicket
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 65537))
	var data struct {
		Error    *int   `json:"error"`
		ErrCode  int    `json:"errcode"`
		OpenID   string `json:"openid"`
		Session  string `json:"session_key"`
		Response struct {
			Params struct {
				Result string `json:"result"`
				ID     string `json:"steamid"`
			} `json:"params"`
			Error json.RawMessage `json:"error"`
		} `json:"response"`
	}
	if err != nil || len(raw) > 65536 || json.Unmarshal(raw, &data) != nil || data.ErrCode != 0 || (data.Error != nil && *data.Error != 0) {
		return "", errTicket
	}
	subject := data.OpenID
	if platform == "pc_steam" {
		params := data.Response.Params
		id, e := strconv.ParseUint(params.ID, 10, 64)
		if e != nil || id == 0 || params.Result != "OK" || len(data.Response.Error) != 0 {
			return "", errTicket
		}
		subject = strconv.FormatUint(id, 10)
	} else if data.Session == "" || (platform == "minigame_douyin" && data.Error == nil) {
		return "", errTicket
	}
	if subject == "" || subject != strings.TrimSpace(subject) {
		return "", errTicket
	}
	digest := sha256.Sum256([]byte(platform + "\x00" + app.id + "\x00" + subject))
	return "ch_" + base64.RawURLEncoding.EncodeToString(digest[:]), nil
}
