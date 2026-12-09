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

func TestExtendedFairPlayBookshelfTrialOOTDPactFireworkAndDualAffix(t *testing.T) {
	secret := "test-strong-secret-key-at-least-24-chars"
	stateFile := filepath.Join(t.TempDir(), "lh_ext_state.json")

	mockBattle := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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

	login := func(uid string) string {
		body, _ := json.Marshal(map[string]string{"user_id": uid, "nickname": uid, "platform": "pc_steam"})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out struct {
			Token string `json:"token"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out.Token
	}
	postAuth := func(path, tok string, payload any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	tokHost := login("u_host")
	tokFriend := login("u_friend")

	// 1) 1-hour free trial must never grant permanent ownership
	recTrial := postAuth("/api/v1/wardrobe/trial", tokFriend, map[string]any{"item_id": "companion_jade_panda"})
	if recTrial.Code != http.StatusOK || !bytes.Contains(recTrial.Body.Bytes(), []byte(`"permanent_granted":false`)) {
		t.Fatalf("expected 1h trial ok without permanent grant, got %d %s", recTrial.Code, recTrial.Body.String())
	}
	if hasString(svc.users["u_friend"].OwnedItems, "companion_jade_panda") {
		t.Fatalf("trial item leaked into permanent OwnedItems")
	}
	// Repeat trial without party pass must be blocked (409)
	if rec := postAuth("/api/v1/wardrobe/trial", tokFriend, map[string]any{"item_id": "companion_jade_panda"}); rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on repeat trial without party pass, got %d", rec.Code)
	}

	// 2) 4-in-1 Choice Box explicit selection (non-gacha)
	recBox := postAuth("/api/v1/shop/purchase", tokHost, map[string]any{
		"receipt_id":     "rc_box_1",
		"choice_box_id":  "choice_spring_treasure_box",
		"chosen_item_id": "companion_jade_panda",
	})
	if recBox.Code != http.StatusOK || !hasString(svc.users["u_host"].OwnedItems, "companion_jade_panda") {
		t.Fatalf("choice box purchase failed: %d %s", recBox.Code, recBox.Body.String())
	}
	// Host also buys mount, dye, party pass, pact, firework, golden scroll
	for i, id := range []string{"mount_golden_pumpkin_cart", "dye_vermilion_gold", "party_host_pass_30d", "pact_sworn_bond", "item_celebration_firework", "item_golden_duel_scroll"} {
		rec := postAuth("/api/v1/shop/purchase", tokHost, map[string]any{
			"receipt_id": "rc_h_" + string(rune('a'+i)),
			"item_id":    id,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("buy %s failed: %d %s", id, rec.Code, rec.Body.String())
		}
	}
	// Equip full OOTD on host and export shareable code
	if rec := postAuth("/api/v1/profile/save", tokHost, map[string]any{
		"expected_version":         1,
		"selected_hero_id":         "sun_wukong",
		"equipped_companion":       "companion_jade_panda",
		"equipped_mount_skin":      "mount_golden_pumpkin_cart",
		"equipped_dye":             "dye_vermilion_gold",
		"competitive_clarity_mode": true,
	}); rec.Code != http.StatusOK {
		t.Fatalf("host equip failed: %d %s", rec.Code, rec.Body.String())
	}
	recCode := postAuth("/api/v1/wardrobe/outfit_code", tokHost, map[string]any{})
	var codeOut struct {
		OutfitCode string `json:"outfit_code"`
	}
	_ = json.Unmarshal(recCode.Body.Bytes(), &codeOut)
	if codeOut.OutfitCode == "" {
		t.Fatalf("empty outfit code")
	}

	// 3) Friend previews & copies OOTD at 85% missing-only discount
	recPrev := postAuth("/api/v1/wardrobe/copy_outfit", tokFriend, map[string]any{"outfit_code": codeOut.OutfitCode, "confirm_purchase": false})
	if recPrev.Code != http.StatusOK || !bytes.Contains(recPrev.Body.Bytes(), []byte(`"discount_percent":15`)) {
		t.Fatalf("copy_outfit preview failed: %d %s", recPrev.Code, recPrev.Body.String())
	}
	recCopy := postAuth("/api/v1/wardrobe/copy_outfit", tokFriend, map[string]any{"outfit_code": codeOut.OutfitCode, "confirm_purchase": true, "receipt_id": "rc_ootd_1"})
	if recCopy.Code != http.StatusOK || !hasString(svc.users["u_friend"].OwnedItems, "mount_golden_pumpkin_cart") {
		t.Fatalf("copy_outfit buy failed: %d %s", recCopy.Code, recCopy.Body.String())
	}

	// 4) Sworn bond pact: 1 buyer binds both players (friend pays 0)
	if rec := postAuth("/api/v1/social/pact", tokHost, map[string]any{"partner_user_id": "u_friend"}); rec.Code != http.StatusOK {
		t.Fatalf("sworn pact failed: %d %s", rec.Code, rec.Body.String())
	}
	if svc.users["u_friend"].SwornPartnerID != "u_host" {
		t.Fatalf("expected mutual sworn partner link")
	}

	// 5) Dual-affix room blocked without party pass, allowed for host with pass + Golden Duel Scroll deducted ONLY on start
	if rec := postAuth("/api/v1/rooms/create", tokFriend, map[string]any{"mode": "classic_pvp", "affix": "speed_festival", "secondary_affix": "chain_fire"}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for dual-affix room without party pass, got %d", rec.Code)
	}
	recRoom := postAuth("/api/v1/rooms/create", tokHost, map[string]any{
		"mode":              "classic_pvp",
		"affix":             "speed_festival",
		"secondary_affix":   "chain_fire",
		"use_golden_scroll": true,
		"public_duel_title": "武林切磋公开赛",
	})
	if recRoom.Code != http.StatusOK {
		t.Fatalf("host dual-affix golden room create failed: %d %s", recRoom.Code, recRoom.Body.String())
	}
	if svc.users["u_host"].GoldenScrollStock != 1 {
		t.Fatalf("golden scroll must NOT be deducted before room actually starts")
	}
	var rmOut struct {
		Room LobbyRoom `json:"room"`
	}
	_ = json.Unmarshal(recRoom.Body.Bytes(), &rmOut)
	if rec := postAuth("/api/v1/rooms/join", tokFriend, map[string]any{"room_id": rmOut.Room.RoomID}); rec.Code != http.StatusOK {
		t.Fatalf("friend join failed: %d", rec.Code)
	}
	// Cast celebration firework in room -> both receive +30 cosmetic coins
	coinsBefore := svc.users["u_friend"].CosmeticCoins
	if rec := postAuth("/api/v1/rooms/firework", tokHost, map[string]any{"room_id": rmOut.Room.RoomID}); rec.Code != http.StatusOK {
		t.Fatalf("firework cast failed: %d %s", rec.Code, rec.Body.String())
	}
	if svc.users["u_friend"].CosmeticCoins != coinsBefore+30 {
		t.Fatalf("expected friend +30 firework gift coins, got %d -> %d", coinsBefore, svc.users["u_friend"].CosmeticCoins)
	}
	// Start room -> golden scroll deducted now
	recStart := postAuth("/api/v1/rooms/start", tokHost, map[string]any{"room_id": rmOut.Room.RoomID})
	if recStart.Code != http.StatusOK || !bytes.Contains(recStart.Body.Bytes(), []byte(`"golden_duel_active":true`)) {
		t.Fatalf("start dual-affix golden room failed: %d %s", recStart.Code, recStart.Body.String())
	}
	if svc.users["u_host"].GoldenScrollStock != 0 {
		t.Fatalf("expected golden scroll deducted after room start")
	}

	// 6) Voluntary ad coop_revive_once MUST be blocked 403 in PVP and allowed in coop_expedition
	if rec := postAuth("/api/v1/ads/reward", tokFriend, map[string]any{"ad_type": "voluntary_rewarded", "ad_slot": "coop_revive_once", "mode": "classic_pvp"}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for coop_revive_once in PVP, got %d", rec.Code)
	}
	if rec := postAuth("/api/v1/ads/reward", tokFriend, map[string]any{"ad_type": "voluntary_rewarded", "ad_slot": "coop_revive_once", "mode": "coop_expedition"}); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for coop_revive_once in coop_expedition, got %d", rec.Code)
	}

	// 7) Never-expiring Travel Pass bookshelf switching & XP rollover + 3-match companion growth (stage 1 -> 2)
	if rec := postAuth("/api/v1/pass/select", tokHost, map[string]any{"pass_id": "pass_lantern_vol2"}); rec.Code != http.StatusOK {
		t.Fatalf("pass select vol2 failed: %d %s", rec.Code, rec.Body.String())
	}
	for i := 1; i <= 3; i++ {
		body, _ := json.Marshal(SettlementPayload{
			RoomID: "rm_growth_" + string(rune('0'+i)),
			Mode:   "coop_expedition",
			Players: []SettlementPlayer{{
				UserID:      "u_host",
				CompanionID: "companion_jade_panda",
				Won:         true,
				PassXP:      250,
				CoinsEarned: 60,
			}},
		})
		req := httptest.NewRequest(http.MethodPost, "/internal/settlement", bytes.NewReader(body))
		req.Header.Set("X-LH-Signature", signBytes(secret, body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("settlement %d failed: %d", i, rec.Code)
		}
	}
	// 3 matches * 250 XP = 750 XP -> fills pass_lantern_vol2 (max 500) and rolls over 250 XP to pass_spring_vol1!
	if svc.users["u_host"].ActivePassID != "pass_spring_vol1" {
		t.Fatalf("expected automatic rollover from maxed vol2 to vol1, got active=%s", svc.users["u_host"].ActivePassID)
	}
	if svc.companionStageLocked(svc.users["u_host"], "companion_jade_panda") != 2 {
		t.Fatalf("expected companion_jade_panda to reach stage 2 (adult) after 3 matches, got %+v", svc.users["u_host"].CompanionProgresses)
	}
}
