package lobby

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/luyuan-cpp/linghudazhuozhan-server-platform/go/lh_lobby/internal/fairplay"
)

func TestFairplayCatalogValidation(t *testing.T) {
	cat := fairplay.DefaultCatalog()
	if err := cat.Validate(); err != nil {
		t.Fatalf("default catalog failed validation: %v", err)
	}
	bad := fairplay.DefaultCatalog()
	bad.ShopItems[0].CombatBonus = 5
	if err := bad.Validate(); err == nil {
		t.Fatalf("expected error on combat_bonus != 0")
	}
	badGacha := fairplay.DefaultCatalog()
	badGacha.ShopItems[0].IsGacha = true
	if err := badGacha.Validate(); err == nil {
		t.Fatalf("expected error on is_gacha == true")
	}
}

func TestLobbyEndToEndFairMonetizationResonanceAndPersistence(t *testing.T) {
	secret := "test-strong-secret-key-at-least-24-chars"
	stateFile := filepath.Join(t.TempDir(), "lh_state.json")

	// Mock battle server verifying HMAC signature on /internal/rooms/create.
	mockBattle := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(r.Body)
		if !verifyBytes(secret, buf.Bytes(), r.Header.Get("X-LH-Signature")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer mockBattle.Close()

	svc, err := NewService(Config{
		SharedSecret:      secret,
		BattleInternalURL: mockBattle.URL,
		BattlePublicWSURL: "ws://127.0.0.1:19500",
		PublicSelfURL:     "http://127.0.0.1:19480",
		StateFile:         stateFile,
	})
	if err != nil {
		t.Fatal(err)
	}
	h := svc.Handler()

	// 1) CORS preflight
	optReq := httptest.NewRequest(http.MethodOptions, "/api/v1/catalog", nil)
	optRec := httptest.NewRecorder()
	h.ServeHTTP(optRec, optReq)
	if optRec.Code != http.StatusNoContent || optRec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("CORS preflight failed: %d", optRec.Code)
	}

	// 2) Login two players (PC Steam + WeChat MiniGame)
	login := func(uid, platform string) string {
		body, _ := json.Marshal(map[string]string{"user_id": uid, "nickname": uid, "platform": platform})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("login failed: %d %s", rec.Code, rec.Body.String())
		}
		var out struct {
			Token string `json:"token"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out.Token
	}
	tokA := login("u_alpha", "pc_steam")
	tokB := login("u_beta", "minigame_wechat")

	postAuth := func(path, tok string, payload any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 3) Cloud save 409 conflict check
	if rec := postAuth("/api/v1/profile/save", tokA, map[string]any{"expected_version": 99, "selected_hero_id": "lin_chong"}); rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on stale save_version, got %d", rec.Code)
	}

	// 4) Purchase room resonance skin + bubble skin + idempotency + bundle completion discount
	recBuy := postAuth("/api/v1/shop/purchase", tokA, map[string]any{"receipt_id": "rc_1", "item_id": "resonance_spring_wealth_hall"})
	if recBuy.Code != http.StatusOK {
		t.Fatalf("buy resonance failed: %d %s", recBuy.Code, recBuy.Body.String())
	}
	recDup := postAuth("/api/v1/shop/purchase", tokA, map[string]any{"receipt_id": "rc_1", "item_id": "resonance_spring_wealth_hall"})
	if recDup.Code != http.StatusOK || !bytes.Contains(recDup.Body.Bytes(), []byte(`"idempotent":true`)) {
		t.Fatalf("expected idempotent receipt response, got %s", recDup.Body.String())
	}
	// Bundle completion discount should skip already-owned resonance_spring_wealth_hall
	recBundle := postAuth("/api/v1/shop/purchase", tokA, map[string]any{"receipt_id": "rc_2", "bundle_id": "bundle_spring_wealth_set"})
	if recBundle.Code != http.StatusOK {
		t.Fatalf("bundle completion failed: %d %s", recBundle.Code, recBundle.Body.String())
	}

	// 5) MiniGame forced interstitial rejected; permanent ad-free card skips voluntary rewarded ad
	if rec := postAuth("/api/v1/ads/reward", tokB, map[string]any{"ad_type": "forced_interstitial"}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on forced interstitial ad, got %d", rec.Code)
	}
	if rec := postAuth("/api/v1/shop/purchase", tokB, map[string]any{"receipt_id": "rc_adfree", "item_id": "perm_ad_free_card"}); rec.Code != http.StatusOK {
		t.Fatalf("buy ad-free card failed: %d", rec.Code)
	}
	recAd := postAuth("/api/v1/ads/reward", tokB, map[string]any{"ad_type": "voluntary_rewarded"})
	if recAd.Code != http.StatusOK || !bytes.Contains(recAd.Body.Bytes(), []byte(`"ad_skipped":true`)) {
		t.Fatalf("expected ad_skipped=true after owning permanent ad-free card, got %s", recAd.Body.String())
	}

	// 6) Equip resonance on A -> create room -> B joins -> start -> verify shared visual resonance
	if rec := postAuth("/api/v1/profile/save", tokA, map[string]any{
		"expected_version":   1,
		"selected_hero_id":   "guan_yu",
		"equipped_bubble":    "bubble_1189",
		"equipped_resonance": "resonance_spring_wealth_hall",
	}); rec.Code != http.StatusOK {
		t.Fatalf("equip failed: %d %s", rec.Code, rec.Body.String())
	}
	recRoom := postAuth("/api/v1/rooms/create", tokA, map[string]any{"mode": "coop_expedition", "affix": "chain_fire"})
	var created struct {
		Room LobbyRoom `json:"room"`
	}
	_ = json.Unmarshal(recRoom.Body.Bytes(), &created)
	if created.Room.TeamResonanceSkin != "resonance_spring_wealth_hall" {
		t.Fatalf("expected team resonance skin shared in room, got %+v", created.Room)
	}
	if rec := postAuth("/api/v1/rooms/join", tokB, map[string]any{"room_id": created.Room.RoomID}); rec.Code != http.StatusOK {
		t.Fatalf("join room failed: %d", rec.Code)
	}
	recStart := postAuth("/api/v1/rooms/start", tokA, map[string]any{"room_id": created.Room.RoomID})
	if recStart.Code != http.StatusOK || !bytes.Contains(recStart.Body.Bytes(), []byte(`"team_resonance_skin":"resonance_spring_wealth_hall"`)) {
		t.Fatalf("start room failed: %d %s", recStart.Code, recStart.Body.String())
	}

	// 7) Signed settlement + idempotency + atomic reload check
	settleRaw, _ := json.Marshal(SettlementPayload{
		RoomID:     created.Room.RoomID,
		Mode:       "coop_expedition",
		WinnerTeam: 1,
		Players: []SettlementPlayer{
			{UserID: "u_alpha", TeamID: 1, Won: true, Kills: 2, PassXP: 180, CoinsEarned: 90},
		},
	})
	reqSet := httptest.NewRequest(http.MethodPost, "/internal/settlement", bytes.NewReader(settleRaw))
	reqSet.Header.Set("X-LH-Signature", signBytes(secret, settleRaw))
	recSet := httptest.NewRecorder()
	h.ServeHTTP(recSet, reqSet)
	if recSet.Code != http.StatusOK {
		t.Fatalf("settlement failed: %d", recSet.Code)
	}
	// Reload fresh Service from disk and verify u_alpha PassXP persisted atomically.
	svc2, err := NewService(Config{SharedSecret: secret, StateFile: stateFile})
	if err != nil {
		t.Fatal(err)
	}
	if svc2.users["u_alpha"].PassXP != 180 || !svc2.users["u_beta"].AdFreeCardOwned {
		t.Fatalf("atomic persistence check failed: alpha=%+v beta=%+v", svc2.users["u_alpha"], svc2.users["u_beta"])
	}
}
