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

	// 1) single-match free trial must never grant permanent ownership
	recTrial := postAuth("/api/v1/wardrobe/trial", tokFriend, map[string]any{"item_id": "companion_jade_panda"})
	if recTrial.Code != http.StatusOK || !bytes.Contains(recTrial.Body.Bytes(), []byte(`"permanent_granted":false`)) {
		t.Fatalf("expected single-match trial ok without permanent grant, got %d %s", recTrial.Code, recTrial.Body.String())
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

func TestSeasonRetroCupShowcaseAndSelfVerifiedWorkshop(t *testing.T) {
	secret := "test-strong-secret-key-at-least-24-chars"
	stateFile := filepath.Join(t.TempDir(), "lh_comm_state.json")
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

	tokAuthor := login("u_author")
	tokChallenger := login("u_challenger")

	// 1) Season retro badge overflow (12 current + 12 retro = unlocks both badges, zero FOMO)
	if rec := postAuth("/api/v1/season/retro_target", tokAuthor, map[string]any{"season_id": "s2_clockwork_kiln"}); rec.Code != http.StatusOK {
		t.Fatalf("set retro target failed: %d %s", rec.Code, rec.Body.String())
	}
	for i := 0; i < 12; i++ {
		body, _ := json.Marshal(SettlementPayload{
			RoomID:  "rm_season_" + string(rune('a'+i)),
			Mode:    "classic_pvp",
			Players: []SettlementPlayer{{UserID: "u_author", Won: true, PassXP: 50, CoinsEarned: 20}},
		})
		req := httptest.NewRequest(http.MethodPost, "/internal/settlement", bytes.NewReader(body))
		req.Header.Set("X-LH-Signature", signBytes(secret, body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("season settlement %d failed", i)
		}
	}
	if !hasString(svc.users["u_author"].UnlockedBadges, "badge_s1_spring_wealth") ||
		!hasString(svc.users["u_author"].UnlockedBadges, "badge_s2_clockwork_kiln") {
		t.Fatalf("expected both active and retro season badges unlocked, got %+v", svc.users["u_author"].UnlockedBadges)
	}

	// 2) Cup 0-stake free prediction & Champion OOTD Showcase registration
	recPred := postAuth("/api/v1/cup/predict", tokChallenger, map[string]any{"match_id": "cup_semi_1", "picked_team": "赤兔青龙队"})
	if recPred.Code != http.StatusOK || !bytes.Contains(recPred.Body.Bytes(), []byte(`"gambling":false`)) {
		t.Fatalf("cup free predict failed: %d %s", recPred.Code, recPred.Body.String())
	}
	if rec := postAuth("/api/v1/cup/showcase_register", tokAuthor, map[string]any{"tagline": "道场擂主欢迎抄穿搭"}); rec.Code != http.StatusOK {
		t.Fatalf("showcase register failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3) UGC Workshop: unowned tile theme blocked (403) -> buy theme -> save draft -> non-author blocked -> author self-verifies -> published -> challenger clears & likes
	if rec := postAuth("/api/v1/workshop/save", tokAuthor, map[string]any{
		"title": "机关双爆", "tile_theme": "workshop_tile_wealth_temple", "crates": []GridCoord{{X: 3, Y: 3}},
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unowned workshop tile theme, got %d", rec.Code)
	}
	if rec := postAuth("/api/v1/shop/purchase", tokAuthor, map[string]any{"receipt_id": "rc_tile_1", "item_id": "workshop_tile_wealth_temple"}); rec.Code != http.StatusOK {
		t.Fatalf("buy workshop tile theme failed: %d", rec.Code)
	}
	recSave := postAuth("/api/v1/workshop/save", tokAuthor, map[string]any{
		"title": "招财一泡破阵", "hint": "拐角放泡", "tile_theme": "workshop_tile_wealth_temple", "bubble_limit": 3,
		"crates": []GridCoord{{X: 3, Y: 1}, {X: 3, Y: 3}}, "walls": []GridCoord{{X: 4, Y: 2}},
	})
	if recSave.Code != http.StatusOK {
		t.Fatalf("workshop save failed: %d %s", recSave.Code, recSave.Body.String())
	}
	var saved struct {
		Puzzle WorkshopPuzzle `json:"puzzle"`
	}
	_ = json.Unmarshal(recSave.Body.Bytes(), &saved)
	if saved.Puzzle.Status != "draft" {
		t.Fatalf("new puzzle must start in draft status")
	}
	if rec := postAuth("/api/v1/workshop/play", tokChallenger, map[string]any{"puzzle_id": saved.Puzzle.PuzzleID}); rec.Code != http.StatusForbidden {
		t.Fatalf("non-author must not play unverified draft puzzle, got %d", rec.Code)
	}
	// Author starts self-verify match and wins -> puzzle auto-publishes
	if rec := postAuth("/api/v1/workshop/play", tokAuthor, map[string]any{"puzzle_id": saved.Puzzle.PuzzleID, "is_author_verify": true}); rec.Code != http.StatusOK {
		t.Fatalf("author verify start failed: %d %s", rec.Code, rec.Body.String())
	}
	verSet, _ := json.Marshal(SettlementPayload{
		RoomID: "rm_ver_1", Mode: "workshop_puzzle", PuzzleID: saved.Puzzle.PuzzleID, PuzzleSpecRev: 1, IsAuthorVerify: true,
		Players: []SettlementPlayer{{UserID: "u_author", Won: true}},
	})
	reqV := httptest.NewRequest(http.MethodPost, "/internal/settlement", bytes.NewReader(verSet))
	reqV.Header.Set("X-LH-Signature", signBytes(secret, verSet))
	h.ServeHTTP(httptest.NewRecorder(), reqV)
	if svc.puzzles[saved.Puzzle.PuzzleID].Status != "published" {
		t.Fatalf("expected puzzle published after author verify settlement")
	}
	// Challenger cannot like before clearing; after clearing, like succeeds (and author cannot self-like)
	if rec := postAuth("/api/v1/workshop/like", tokChallenger, map[string]any{"puzzle_id": saved.Puzzle.PuzzleID}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 liking uncleared puzzle, got %d", rec.Code)
	}
	chalSet, _ := json.Marshal(SettlementPayload{
		RoomID: "rm_chal_1", Mode: "workshop_puzzle", PuzzleID: saved.Puzzle.PuzzleID, PuzzleSpecRev: 1,
		Players: []SettlementPlayer{{UserID: "u_challenger", Won: true}},
	})
	reqC := httptest.NewRequest(http.MethodPost, "/internal/settlement", bytes.NewReader(chalSet))
	reqC.Header.Set("X-LH-Signature", signBytes(secret, chalSet))
	h.ServeHTTP(httptest.NewRecorder(), reqC)
	if rec := postAuth("/api/v1/workshop/like", tokChallenger, map[string]any{"puzzle_id": saved.Puzzle.PuzzleID}); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 liking cleared puzzle, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := postAuth("/api/v1/workshop/like", tokAuthor, map[string]any{"puzzle_id": saved.Puzzle.PuzzleID}); rec.Code != http.StatusForbidden {
		t.Fatalf("author must not self-like puzzle, got %d", rec.Code)
	}
	// Editing published puzzle MUST demote back to draft!
	recEdit := postAuth("/api/v1/workshop/save", tokAuthor, map[string]any{
		"puzzle_id": saved.Puzzle.PuzzleID, "title": "修改版招财破阵", "crates": []GridCoord{{X: 5, Y: 5}},
	})
	if recEdit.Code != http.StatusOK || svc.puzzles[saved.Puzzle.PuzzleID].Status != "draft" || svc.puzzles[saved.Puzzle.PuzzleID].SpecRevision != 2 {
		t.Fatalf("editing published puzzle must reset to draft and bump revision: %+v", svc.puzzles[saved.Puzzle.PuzzleID])
	}
}

func TestSecuritySessionTTLFireworkGuardsAndRoomValidation(t *testing.T) {
	svc, err := NewService(Config{
		SharedSecret: "test-strong-secret-key-at-least-24-chars",
		StateFile:    filepath.Join(t.TempDir(), "sec_state.json"),
	})
	if err != nil {
		t.Fatal(err)
	}
	h := svc.Handler()

	login := func(uid, nick string) string {
		body, _ := json.Marshal(map[string]string{"user_id": uid, "nickname": nick, "platform": "pc_steam"})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("login failed: %d", rec.Code)
		}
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

	tokA := login("u_sec_a", "超长道号测试一二三四五六七八九十甲乙丙丁戊己庚辛壬癸超过二十四字")
	tokOutsider := login("u_sec_out", "路人甲")
	if len([]rune(svc.users["u_sec_a"].Nickname)) != 24 {
		t.Fatalf("expected nickname truncated to 24 runes, got %q", svc.users["u_sec_a"].Nickname)
	}

	// Invalid mode / affix must return 400
	if rec := postAuth("/api/v1/rooms/create", tokA, map[string]any{"mode": "hacked_mode"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid mode, got %d", rec.Code)
	}
	if rec := postAuth("/api/v1/rooms/create", tokA, map[string]any{"mode": "classic_pvp", "affix": "god_mode"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid affix, got %d", rec.Code)
	}

	recRoom := postAuth("/api/v1/rooms/create", tokA, map[string]any{"mode": "classic_pvp", "affix": "standard"})
	var created struct {
		Room LobbyRoom `json:"room"`
	}
	_ = json.Unmarshal(recRoom.Body.Bytes(), &created)

	// Non-member cannot fire room fireworks (403)
	svc.users["u_sec_out"].FireworkStock = 3
	if rec := postAuth("/api/v1/rooms/firework", tokOutsider, map[string]any{"room_id": created.Room.RoomID}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on outsider firework cast, got %d", rec.Code)
	}

	// Per-room firework cap (5) -> 6th returns 429
	svc.users["u_sec_a"].FireworkStock = 10
	for i := 0; i < maxFireworksPerRoom; i++ {
		if rec := postAuth("/api/v1/rooms/firework", tokA, map[string]any{"room_id": created.Room.RoomID}); rec.Code != http.StatusOK {
			t.Fatalf("firework %d failed: %d %s", i+1, rec.Code, rec.Body.String())
		}
	}
	if rec := postAuth("/api/v1/rooms/firework", tokA, map[string]any{"room_id": created.Room.RoomID}); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after room firework cap, got %d", rec.Code)
	}

	// Expired session token must be rejected with 401 and evicted
	svc.mu.Lock()
	st := svc.tokens[tokOutsider]
	st.ExpiresAt = 1
	svc.tokens[tokOutsider] = st
	svc.mu.Unlock()
	reqExp := httptest.NewRequest(http.MethodGet, "/api/v1/profile", nil)
	reqExp.Header.Set("Authorization", "Bearer "+tokOutsider)
	recExp := httptest.NewRecorder()
	h.ServeHTTP(recExp, reqExp)
	if recExp.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for expired token, got %d", recExp.Code)
	}
	svc.mu.Lock()
	_, stillPresent := svc.tokens[tokOutsider]
	svc.mu.Unlock()
	if stillPresent {
		t.Fatalf("expected expired token evicted from memory")
	}
}

func TestRoomBotDifficultyNormalizationAndBattlePassThrough(t *testing.T) {
	secret := "test-strong-secret-key-at-least-24-chars"
	stateFile := filepath.Join(t.TempDir(), "lh_diff_state.json")
	var received battleCreateReq
	mockBattle := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&received)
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

	loginBody, _ := json.Marshal(map[string]string{"user_id": "u_diff", "nickname": "测AI", "platform": "pc_steam"})
	recLogin := httptest.NewRecorder()
	h.ServeHTTP(recLogin, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody)))
	var loginOut struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(recLogin.Body.Bytes(), &loginOut)

	postAuth := func(path string, payload any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+loginOut.Token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// Unknown value must normalize to "normal".
	recBad := postAuth("/api/v1/rooms/create", map[string]any{"mode": "classic_pvp", "bot_difficulty": "godmode"})
	if recBad.Code != http.StatusOK || !bytes.Contains(recBad.Body.Bytes(), []byte(`"bot_difficulty":"normal"`)) {
		t.Fatalf("expected invalid bot_difficulty normalized to normal, got %d %s", recBad.Code, recBad.Body.String())
	}

	// Valid "master" must persist on room and pass through to battle server.
	recMaster := postAuth("/api/v1/rooms/create", map[string]any{"mode": "classic_pvp", "bot_difficulty": "master"})
	var created struct {
		Room LobbyRoom `json:"room"`
	}
	_ = json.Unmarshal(recMaster.Body.Bytes(), &created)
	if created.Room.BotDifficulty != "master" {
		t.Fatalf("expected master difficulty on room, got %q", created.Room.BotDifficulty)
	}
	recStart := postAuth("/api/v1/rooms/start", map[string]any{"room_id": created.Room.RoomID})
	if recStart.Code != http.StatusOK || !bytes.Contains(recStart.Body.Bytes(), []byte(`"bot_difficulty":"master"`)) {
		t.Fatalf("expected start response bot_difficulty=master, got %d %s", recStart.Code, recStart.Body.String())
	}
	if received.BotDifficulty != "master" {
		t.Fatalf("expected battle create payload bot_difficulty=master, got %q", received.BotDifficulty)
	}
}
