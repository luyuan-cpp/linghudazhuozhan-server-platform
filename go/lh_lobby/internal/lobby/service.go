package lobby

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/luyuan-cpp/linghudazhuozhan-server-platform/go/lh_lobby/internal/fairplay"
)

// All HTTP payloads use Unity JsonUtility-compatible flat arrays (no dynamic maps).

type UserProfile struct {
	UserID            string   `json:"user_id"`
	Nickname          string   `json:"nickname"`
	Platform          string   `json:"platform"`
	SaveVersion       int      `json:"save_version"`
	SelectedHeroID    string   `json:"selected_hero_id"`
	EquippedBubble    string   `json:"equipped_bubble"`
	EquippedOutfit    string   `json:"equipped_outfit"`
	EquippedResonance string   `json:"equipped_resonance"`
	EquippedFrame     string   `json:"equipped_frame"`
	JadeBalance       int      `json:"jade_balance"`
	CosmeticCoins     int      `json:"cosmetic_coins"`
	OwnedItems        []string `json:"owned_items"`
	AdFreeCardOwned   bool     `json:"ad_free_card_owned"`
	PassUnlocked      bool     `json:"pass_unlocked"`
	PassXP            int      `json:"pass_xp"`
	ClaimedFreeLvls   []int    `json:"claimed_free_lvls"`
	ClaimedPremLvls   []int    `json:"claimed_prem_lvls"`
	ReservoirCoins    int      `json:"reservoir_coins"`
	MatchesPlayed     int      `json:"matches_played"`
	MatchesWon        int      `json:"matches_won"`
	TotalKills        int      `json:"total_kills"`
	TotalRescues      int      `json:"total_rescues"`
	LastLoginUnix     int64    `json:"last_login_unix"`
}

type RoomMember struct {
	UserID       string `json:"user_id"`
	Nickname     string `json:"nickname"`
	HeroID       string `json:"hero_id"`
	BubbleSkinID string `json:"bubble_skin_id"`
	OutfitID     string `json:"outfit_id"`
	ResonanceID  string `json:"resonance_id"`
	TeamID       int    `json:"team_id"`
	Ready        bool   `json:"ready"`
}

type LobbyRoom struct {
	RoomID            string       `json:"room_id"`
	HostUserID        string       `json:"host_user_id"`
	Mode              string       `json:"mode"`
	MapID             string       `json:"map_id"`
	Affix             string       `json:"affix"`
	Status            string       `json:"status"` // waiting, in_battle, finished
	TeamResonanceSkin string       `json:"team_resonance_skin"`
	HostSharedDLC     bool         `json:"host_shared_dlc"`
	Members           []RoomMember `json:"members"`
}

type ticketClaims struct {
	RoomID       string `json:"room_id"`
	UserID       string `json:"user_id"`
	Nickname     string `json:"nickname"`
	HeroID       string `json:"hero_id"`
	BubbleSkinID string `json:"bubble_skin_id"`
	OutfitID     string `json:"outfit_id"`
	TeamID       int    `json:"team_id"`
	ExpUnix      int64  `json:"exp_unix"`
}

type battleCreatePlayer struct {
	UserID       string `json:"user_id"`
	Nickname     string `json:"nickname"`
	HeroID       string `json:"hero_id"`
	BubbleSkinID string `json:"bubble_skin_id"`
	OutfitID     string `json:"outfit_id"`
	TeamID       int    `json:"team_id"`
}

type battleCreateReq struct {
	RoomID            string               `json:"room_id"`
	Mode              string               `json:"mode"`
	MapID             string               `json:"map_id"`
	Affix             string               `json:"affix"`
	TeamResonanceSkin string               `json:"team_resonance_skin"`
	SettlementURL     string               `json:"settlement_url"`
	Players           []battleCreatePlayer `json:"players"`
}

type SettlementPlayer struct {
	UserID       string `json:"user_id"`
	TeamID       int    `json:"team_id"`
	HeroID       string `json:"hero_id"`
	Won          bool   `json:"won"`
	Kills        int    `json:"kills"`
	Rescues      int    `json:"rescues"`
	Pickups      int    `json:"pickups"`
	BossDamage   int    `json:"boss_damage"`
	BunDelivered int    `json:"bun_delivered"`
	PassXP       int    `json:"pass_xp"`
	CoinsEarned  int    `json:"coins_earned"`
}

type SettlementPayload struct {
	RoomID              string             `json:"room_id"`
	Mode                string             `json:"mode"`
	MapID               string             `json:"map_id"`
	Affix               string             `json:"affix"`
	WinnerTeam          int                `json:"winner_team"`
	DurationSec         int                `json:"duration_sec"`
	TeamResonanceActive bool               `json:"team_resonance_active"`
	Players             []SettlementPlayer `json:"players"`
}

type Config struct {
	SharedSecret      string
	BattleInternalURL string
	BattlePublicWSURL string
	PublicSelfURL     string
	StateFile         string
}

type Service struct {
	cfg        Config
	catalog    fairplay.Catalog
	itemByID   map[string]fairplay.ShopItem
	bundleByID map[string]fairplay.BundleDef
	httpClient *http.Client

	mu                sync.Mutex
	users             map[string]*UserProfile
	tokens            map[string]string // token -> userID
	rooms             map[string]*LobbyRoom
	processedReceipts map[string]bool
	settledRooms      map[string]bool
}

func NewService(cfg Config) (*Service, error) {
	cat := fairplay.DefaultCatalog()
	if err := cat.Validate(); err != nil {
		return nil, err
	}
	s := &Service{
		cfg:               cfg,
		catalog:           cat,
		itemByID:          make(map[string]fairplay.ShopItem, len(cat.ShopItems)),
		bundleByID:        make(map[string]fairplay.BundleDef, len(cat.Bundles)),
		httpClient:        &http.Client{Timeout: 6 * time.Second},
		users:             make(map[string]*UserProfile),
		tokens:            make(map[string]string),
		rooms:             make(map[string]*LobbyRoom),
		processedReceipts: make(map[string]bool),
		settledRooms:      make(map[string]bool),
	}
	for _, it := range cat.ShopItems {
		s.itemByID[it.ItemID] = it
	}
	for _, b := range cat.Bundles {
		s.bundleByID[b.BundleID] = b
	}
	st, err := loadStateFile(cfg.StateFile)
	if err != nil {
		return nil, err
	}
	for i := range st.Users {
		u := st.Users[i]
		cp := u
		s.users[cp.UserID] = &cp
	}
	for _, rc := range st.ProcessedReceipts {
		s.processedReceipts[rc] = true
	}
	for _, rm := range st.SettledRooms {
		s.settledRooms[rm] = true
	}
	return s, nil
}

func (s *Service) persistLocked() error {
	if s.cfg.StateFile == "" {
		return nil
	}
	users := make([]UserProfile, 0, len(s.users))
	for _, u := range s.users {
		users = append(users, *u)
	}
	sort.Slice(users, func(i, j int) bool { return users[i].UserID < users[j].UserID })
	receipts := make([]string, 0, len(s.processedReceipts))
	for r := range s.processedReceipts {
		receipts = append(receipts, r)
	}
	sort.Strings(receipts)
	rooms := make([]string, 0, len(s.settledRooms))
	for r := range s.settledRooms {
		rooms = append(rooms, r)
	}
	sort.Strings(rooms)
	return saveStateAtomic(s.cfg.StateFile, PersistedState{
		Users:             users,
		ProcessedReceipts: receipts,
		SettledRooms:      rooms,
	})
}

func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/api/v1/catalog", s.handleCatalog)
	mux.HandleFunc("/api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("/api/v1/profile", s.handleProfile)
	mux.HandleFunc("/api/v1/profile/save", s.handleProfileSave)
	mux.HandleFunc("/api/v1/shop/purchase", s.handleShopPurchase)
	mux.HandleFunc("/api/v1/ads/reward", s.handleAdReward)
	mux.HandleFunc("/api/v1/pass/unlock", s.handlePassUnlock)
	mux.HandleFunc("/api/v1/pass/claim", s.handlePassClaim)
	mux.HandleFunc("/api/v1/reservoir/claim", s.handleReservoirClaim)
	mux.HandleFunc("/api/v1/rooms/create", s.handleRoomCreate)
	mux.HandleFunc("/api/v1/rooms/list", s.handleRoomList)
	mux.HandleFunc("/api/v1/rooms/join", s.handleRoomJoin)
	mux.HandleFunc("/api/v1/rooms/ready", s.handleRoomReady)
	mux.HandleFunc("/api/v1/rooms/leave", s.handleRoomLeave)
	mux.HandleFunc("/api/v1/rooms/start", s.handleRoomStart)
	mux.HandleFunc("/api/v1/rooms/reconnect", s.handleRoomReconnect)
	mux.HandleFunc("/internal/settlement", s.handleSettlement)
	return withCORS(mux)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-LH-Signature")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func signBytes(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func verifyBytes(secret string, body []byte, sig string) bool {
	if secret == "" || sig == "" {
		return false
	}
	expected := signBytes(secret, body)
	return hmac.Equal([]byte(strings.ToLower(expected)), []byte(strings.ToLower(strings.TrimSpace(sig))))
}

func signTicket(secret string, c ticketClaims) (string, error) {
	raw, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	b64 := base64.RawURLEncoding.EncodeToString(raw)
	return b64 + "." + signBytes(secret, []byte(b64)), nil
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Service) authUserLocked(r *http.Request) (*UserProfile, bool) {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return nil, false
	}
	tok := strings.TrimSpace(auth[7:])
	uid, ok := s.tokens[tok]
	if !ok {
		return nil, false
	}
	u, ok := s.users[uid]
	return u, ok
}

func hasString(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func hasInt(list []int, target int) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func (s *Service) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, struct {
		OK          bool   `json:"ok"`
		Service     string `json:"service"`
		ZeroP2W     bool   `json:"zero_p2w"`
		ZeroGacha   bool   `json:"zero_gacha"`
		PassEternal bool   `json:"pass_never_expires"`
	}{
		OK:          true,
		Service:     "lh-lobby",
		ZeroP2W:     s.catalog.Redlines.ZeroPayToWin,
		ZeroGacha:   s.catalog.Redlines.ZeroGacha,
		PassEternal: s.catalog.Redlines.PassNeverExpires,
	})
}

func (s *Service) handleCatalog(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.catalog)
}

func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	var req struct {
		UserID   string `json:"user_id"`
		Nickname string `json:"nickname"`
		Platform string `json:"platform"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "invalid json"})
		return
	}
	uid := strings.TrimSpace(req.UserID)
	if uid == "" {
		uid = "player_" + randHex(4)
	}
	nick := strings.TrimSpace(req.Nickname)
	if nick == "" {
		nick = uid
	}
	platform := strings.TrimSpace(req.Platform)
	if platform == "" {
		platform = "pc_steam"
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	u, exists := s.users[uid]
	now := time.Now().Unix()
	if !exists {
		u = &UserProfile{
			UserID:          uid,
			Nickname:        nick,
			Platform:        platform,
			SaveVersion:     1,
			SelectedHeroID:  "guan_yu",
			JadeBalance:     1000, // Starter allowance for testing & fair cosmetics
			CosmeticCoins:   200,
			OwnedItems:      []string{},
			ClaimedFreeLvls: []int{},
			ClaimedPremLvls: []int{},
			ReservoirCoins:  120, // Initial rolling returnee reservoir pool (no daily punishment)
			LastLoginUnix:   now,
		}
		s.users[uid] = u
	} else {
		u.Platform = platform
		if req.Nickname != "" {
			u.Nickname = nick
		}
		// Gently accumulate rolling returnee reservoir up to 4 weeks (cap 480) if player took a break.
		if now-u.LastLoginUnix >= 3600 {
			u.ReservoirCoins = min(480, u.ReservoirCoins+60)
		}
		u.LastLoginUnix = now
	}
	token := "lh_" + randHex(16)
	s.tokens[token] = uid
	_ = s.persistLocked()

	writeJSON(w, http.StatusOK, struct {
		OK      bool        `json:"ok"`
		Token   string      `json:"token"`
		Profile UserProfile `json:"profile"`
	}{OK: true, Token: token, Profile: *u})
}

func (s *Service) handleProfile(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.authUserLocked(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "unauthorized"})
		return
	}
	writeJSON(w, http.StatusOK, struct {
		OK      bool        `json:"ok"`
		Profile UserProfile `json:"profile"`
	}{OK: true, Profile: *u})
}

func (s *Service) handleProfileSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	var req struct {
		ExpectedVersion   int    `json:"expected_version"`
		SelectedHeroID    string `json:"selected_hero_id"`
		EquippedBubble    string `json:"equipped_bubble"`
		EquippedOutfit    string `json:"equipped_outfit"`
		EquippedResonance string `json:"equipped_resonance"`
		EquippedFrame     string `json:"equipped_frame"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "invalid json"})
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.authUserLocked(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "unauthorized"})
		return
	}
	if req.ExpectedVersion > 0 && req.ExpectedVersion != u.SaveVersion {
		writeJSON(w, http.StatusConflict, struct {
			OK            bool   `json:"ok"`
			Message       string `json:"message"`
			ServerVersion int    `json:"server_version"`
		}{OK: false, Message: "save version conflict", ServerVersion: u.SaveVersion})
		return
	}
	if req.SelectedHeroID != "" {
		u.SelectedHeroID = req.SelectedHeroID
	}
	if req.EquippedBubble == "" || hasString(u.OwnedItems, req.EquippedBubble) {
		u.EquippedBubble = req.EquippedBubble
	}
	if req.EquippedOutfit == "" || hasString(u.OwnedItems, req.EquippedOutfit) {
		u.EquippedOutfit = req.EquippedOutfit
	}
	if req.EquippedResonance == "" || hasString(u.OwnedItems, req.EquippedResonance) {
		u.EquippedResonance = req.EquippedResonance
	}
	if req.EquippedFrame == "" || hasString(u.OwnedItems, req.EquippedFrame) {
		u.EquippedFrame = req.EquippedFrame
	}
	u.SaveVersion++
	_ = s.persistLocked()

	writeJSON(w, http.StatusOK, struct {
		OK      bool        `json:"ok"`
		Profile UserProfile `json:"profile"`
	}{OK: true, Profile: *u})
}

func (s *Service) handleShopPurchase(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	var req struct {
		ReceiptID    string `json:"receipt_id"`
		ItemID       string `json:"item_id"`
		BundleID     string `json:"bundle_id"`
		GiftToUserID string `json:"gift_to_user_id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "invalid json"})
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	buyer, ok := s.authUserLocked(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "unauthorized"})
		return
	}
	if req.ReceiptID != "" && s.processedReceipts[req.ReceiptID] {
		writeJSON(w, http.StatusOK, struct {
			OK         bool        `json:"ok"`
			Idempotent bool        `json:"idempotent"`
			Profile    UserProfile `json:"profile"`
		}{OK: true, Idempotent: true, Profile: *buyer})
		return
	}

	recipient := buyer
	if req.GiftToUserID != "" && req.GiftToUserID != buyer.UserID {
		target, exists := s.users[req.GiftToUserID]
		if !exists {
			writeJSON(w, http.StatusNotFound, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "gift recipient not found"})
			return
		}
		recipient = target
	}

	var grantIDs []string
	totalCost := 0

	if req.BundleID != "" {
		b, exists := s.bundleByID[req.BundleID]
		if !exists {
			writeJSON(w, http.StatusNotFound, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "bundle not found"})
			return
		}
		if b.CombatBonus != 0 || b.IsGacha {
			writeJSON(w, http.StatusForbidden, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "fairplay violation"})
			return
		}
		rawMissing := 0
		for _, id := range b.ItemIDs {
			if hasString(recipient.OwnedItems, id) {
				continue
			}
			it := s.itemByID[id]
			rawMissing += it.PriceJade
			grantIDs = append(grantIDs, id)
		}
		if len(grantIDs) == 0 {
			writeJSON(w, http.StatusBadRequest, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "all bundle items already owned"})
			return
		}
		totalCost = (rawMissing * (100 - b.DiscountPercent)) / 100
	} else {
		it, exists := s.itemByID[req.ItemID]
		if !exists {
			writeJSON(w, http.StatusNotFound, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "item not found"})
			return
		}
		if it.CombatBonus != 0 || it.IsGacha {
			writeJSON(w, http.StatusForbidden, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "fairplay violation"})
			return
		}
		if recipient != buyer && !it.Giftable {
			writeJSON(w, http.StatusBadRequest, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "item is not giftable"})
			return
		}
		if hasString(recipient.OwnedItems, it.ItemID) {
			writeJSON(w, http.StatusBadRequest, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "item already owned"})
			return
		}
		totalCost = it.PriceJade
		grantIDs = []string{it.ItemID}
	}

	if buyer.JadeBalance < totalCost {
		writeJSON(w, http.StatusPaymentRequired, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "insufficient jade balance"})
		return
	}

	buyer.JadeBalance -= totalCost
	for _, id := range grantIDs {
		recipient.OwnedItems = append(recipient.OwnedItems, id)
		if id == "perm_ad_free_card" {
			recipient.AdFreeCardOwned = true
		}
	}
	sort.Strings(recipient.OwnedItems)
	if req.ReceiptID != "" {
		s.processedReceipts[req.ReceiptID] = true
	}
	_ = s.persistLocked()

	writeJSON(w, http.StatusOK, struct {
		OK          bool        `json:"ok"`
		ChargedJade int         `json:"charged_jade"`
		GrantedIDs  []string    `json:"granted_ids"`
		CombatBonus int         `json:"combat_bonus"`
		Profile     UserProfile `json:"profile"`
	}{
		OK:          true,
		ChargedJade: totalCost,
		GrantedIDs:  grantIDs,
		CombatBonus: 0,
		Profile:     *buyer,
	})
}

func (s *Service) handleAdReward(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	var req struct {
		AdType string `json:"ad_type"` // MUST be "voluntary_rewarded"
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "invalid json"})
		return
	}
	if req.AdType != "voluntary_rewarded" {
		writeJSON(w, http.StatusForbidden, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "forced interstitial ads are forbidden by fairplay redlines"})
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.authUserLocked(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "unauthorized"})
		return
	}
	const rewardCoins = 50
	u.CosmeticCoins += rewardCoins
	_ = s.persistLocked()

	writeJSON(w, http.StatusOK, struct {
		OK            bool        `json:"ok"`
		AdSkipped     bool        `json:"ad_skipped"`
		CoinsGranted  int         `json:"coins_granted"`
		CombatBonus   int         `json:"combat_bonus"`
		Profile       UserProfile `json:"profile"`
	}{
		OK:           true,
		AdSkipped:    u.AdFreeCardOwned,
		CoinsGranted: rewardCoins,
		CombatBonus:  0,
		Profile:      *u,
	})
}

func (s *Service) handlePassUnlock(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.authUserLocked(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "unauthorized"})
		return
	}
	pass := s.catalog.TravelPass[0]
	if !u.PassUnlocked {
		if u.JadeBalance < pass.PriceJade {
			writeJSON(w, http.StatusPaymentRequired, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "insufficient jade balance"})
			return
		}
		u.JadeBalance -= pass.PriceJade
		u.PassUnlocked = true
		_ = s.persistLocked()
	}
	writeJSON(w, http.StatusOK, struct {
		OK           bool        `json:"ok"`
		NeverExpires bool        `json:"never_expires"`
		Profile      UserProfile `json:"profile"`
	}{OK: true, NeverExpires: pass.NeverExpires, Profile: *u})
}

func (s *Service) handlePassClaim(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.authUserLocked(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "unauthorized"})
		return
	}
	pass := s.catalog.TravelPass[0]
	grantedCoins := 0
	var grantedItems []string
	for _, tier := range pass.Tiers {
		if u.PassXP < tier.RequiredXP {
			continue
		}
		if !hasInt(u.ClaimedFreeLvls, tier.Level) {
			u.ClaimedFreeLvls = append(u.ClaimedFreeLvls, tier.Level)
			u.CosmeticCoins += tier.FreeCoins
			grantedCoins += tier.FreeCoins
		}
		if u.PassUnlocked && !hasInt(u.ClaimedPremLvls, tier.Level) {
			u.ClaimedPremLvls = append(u.ClaimedPremLvls, tier.Level)
			u.CosmeticCoins += tier.PremiumCoins
			grantedCoins += tier.PremiumCoins
			if tier.PremiumItemID != "" && !hasString(u.OwnedItems, tier.PremiumItemID) {
				u.OwnedItems = append(u.OwnedItems, tier.PremiumItemID)
				grantedItems = append(grantedItems, tier.PremiumItemID)
			}
		}
	}
	sort.Ints(u.ClaimedFreeLvls)
	sort.Ints(u.ClaimedPremLvls)
	sort.Strings(u.OwnedItems)
	_ = s.persistLocked()

	writeJSON(w, http.StatusOK, struct {
		OK           bool        `json:"ok"`
		NeverExpires bool        `json:"never_expires"`
		GrantedCoins int         `json:"granted_coins"`
		GrantedItems []string    `json:"granted_items"`
		Profile      UserProfile `json:"profile"`
	}{
		OK:           true,
		NeverExpires: true,
		GrantedCoins: grantedCoins,
		GrantedItems: grantedItems,
		Profile:      *u,
	})
}

func (s *Service) handleReservoirClaim(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.authUserLocked(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "unauthorized"})
		return
	}
	claimed := u.ReservoirCoins
	u.CosmeticCoins += claimed
	u.ReservoirCoins = 0
	_ = s.persistLocked()

	writeJSON(w, http.StatusOK, struct {
		OK           bool        `json:"ok"`
		ClaimedCoins int         `json:"claimed_coins"`
		Profile      UserProfile `json:"profile"`
	}{OK: true, ClaimedCoins: claimed, Profile: *u})
}

func (s *Service) recomputeRoomSharedPerksLocked(rm *LobbyRoom) {
	rm.TeamResonanceSkin = ""
	rm.HostSharedDLC = false
	for _, m := range rm.Members {
		if m.ResonanceID != "" && rm.TeamResonanceSkin == "" {
			rm.TeamResonanceSkin = m.ResonanceID
		}
		if m.UserID == rm.HostUserID {
			if host, ok := s.users[m.UserID]; ok && hasString(host.OwnedItems, "dlc_spring_expedition_pack") {
				rm.HostSharedDLC = true
			}
		}
	}
}

func (s *Service) handleRoomCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	var req struct {
		Mode  string `json:"mode"`
		MapID string `json:"map_id"`
		Affix string `json:"affix"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req)

	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.authUserLocked(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "unauthorized"})
		return
	}
	if req.Mode == "" {
		req.Mode = "classic_pvp"
	}
	if req.MapID == "" {
		req.MapID = "spring_town_01"
	}
	if req.Affix == "" {
		req.Affix = "standard"
	}
	roomID := "lhroom_" + randHex(4)
	rm := &LobbyRoom{
		RoomID:     roomID,
		HostUserID: u.UserID,
		Mode:       req.Mode,
		MapID:      req.MapID,
		Affix:      req.Affix,
		Status:     "waiting",
		Members: []RoomMember{{
			UserID:       u.UserID,
			Nickname:     u.Nickname,
			HeroID:       u.SelectedHeroID,
			BubbleSkinID: bubbleSkinNum(u.EquippedBubble),
			OutfitID:     u.EquippedOutfit,
			ResonanceID:  u.EquippedResonance,
			TeamID:       1,
			Ready:        true,
		}},
	}
	s.recomputeRoomSharedPerksLocked(rm)
	s.rooms[roomID] = rm

	writeJSON(w, http.StatusOK, struct {
		OK   bool      `json:"ok"`
		Room LobbyRoom `json:"room"`
	}{OK: true, Room: *rm})
}

func bubbleSkinNum(itemID string) string {
	return strings.TrimPrefix(itemID, "bubble_")
}

func (s *Service) handleRoomList(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := make([]LobbyRoom, 0, len(s.rooms))
	for _, rm := range s.rooms {
		if rm.Status == "waiting" {
			list = append(list, *rm)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].RoomID < list[j].RoomID })
	writeJSON(w, http.StatusOK, struct {
		OK    bool        `json:"ok"`
		Rooms []LobbyRoom `json:"rooms"`
	}{OK: true, Rooms: list})
}

func (s *Service) handleRoomJoin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	var req struct {
		RoomID string `json:"room_id"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req)

	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.authUserLocked(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "unauthorized"})
		return
	}
	rm, exists := s.rooms[req.RoomID]
	if !exists || rm.Status != "waiting" {
		writeJSON(w, http.StatusNotFound, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "room not joinable"})
		return
	}
	for _, m := range rm.Members {
		if m.UserID == u.UserID {
			writeJSON(w, http.StatusOK, struct {
				OK   bool      `json:"ok"`
				Room LobbyRoom `json:"room"`
			}{OK: true, Room: *rm})
			return
		}
	}
	if len(rm.Members) >= 4 {
		writeJSON(w, http.StatusConflict, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "room full"})
		return
	}
	team := (len(rm.Members) % 2) + 1
	if rm.Mode == "coop_expedition" {
		team = 1
	}
	rm.Members = append(rm.Members, RoomMember{
		UserID:       u.UserID,
		Nickname:     u.Nickname,
		HeroID:       u.SelectedHeroID,
		BubbleSkinID: bubbleSkinNum(u.EquippedBubble),
		OutfitID:     u.EquippedOutfit,
		ResonanceID:  u.EquippedResonance,
		TeamID:       team,
		Ready:        true,
	})
	s.recomputeRoomSharedPerksLocked(rm)

	writeJSON(w, http.StatusOK, struct {
		OK   bool      `json:"ok"`
		Room LobbyRoom `json:"room"`
	}{OK: true, Room: *rm})
}

func (s *Service) handleRoomReady(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RoomID string `json:"room_id"`
		Ready  bool   `json:"ready"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req)

	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.authUserLocked(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "unauthorized"})
		return
	}
	rm, exists := s.rooms[req.RoomID]
	if !exists {
		writeJSON(w, http.StatusNotFound, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "room not found"})
		return
	}
	for i := range rm.Members {
		if rm.Members[i].UserID == u.UserID {
			rm.Members[i].Ready = req.Ready
		}
	}
	writeJSON(w, http.StatusOK, struct {
		OK   bool      `json:"ok"`
		Room LobbyRoom `json:"room"`
	}{OK: true, Room: *rm})
}

func (s *Service) handleRoomLeave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RoomID string `json:"room_id"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req)

	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.authUserLocked(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "unauthorized"})
		return
	}
	rm, exists := s.rooms[req.RoomID]
	if !exists {
		writeJSON(w, http.StatusOK, struct {
			OK bool `json:"ok"`
		}{OK: true})
		return
	}
	kept := rm.Members[:0]
	for _, m := range rm.Members {
		if m.UserID != u.UserID {
			kept = append(kept, m)
		}
	}
	rm.Members = kept
	if len(rm.Members) == 0 {
		delete(s.rooms, req.RoomID)
	} else {
		if rm.HostUserID == u.UserID {
			rm.HostUserID = rm.Members[0].UserID
		}
		s.recomputeRoomSharedPerksLocked(rm)
	}
	writeJSON(w, http.StatusOK, struct {
		OK bool `json:"ok"`
	}{OK: true})
}

type MemberTicket struct {
	UserID string `json:"user_id"`
	Ticket string `json:"ticket"`
}

func (s *Service) handleRoomStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	var req struct {
		RoomID string `json:"room_id"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req)

	s.mu.Lock()
	u, ok := s.authUserLocked(r)
	if !ok {
		s.mu.Unlock()
		writeJSON(w, http.StatusUnauthorized, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "unauthorized"})
		return
	}
	rm, exists := s.rooms[req.RoomID]
	if !exists {
		s.mu.Unlock()
		writeJSON(w, http.StatusNotFound, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "room not found"})
		return
	}
	if rm.HostUserID != u.UserID {
		s.mu.Unlock()
		writeJSON(w, http.StatusForbidden, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "only host can start room"})
		return
	}
	s.recomputeRoomSharedPerksLocked(rm)

	players := make([]battleCreatePlayer, 0, len(rm.Members))
	for _, m := range rm.Members {
		players = append(players, battleCreatePlayer{
			UserID:       m.UserID,
			Nickname:     m.Nickname,
			HeroID:       m.HeroID,
			BubbleSkinID: m.BubbleSkinID,
			OutfitID:     m.OutfitID,
			TeamID:       m.TeamID,
		})
	}
	createPayload := battleCreateReq{
		RoomID:            rm.RoomID,
		Mode:              rm.Mode,
		MapID:             rm.MapID,
		Affix:             rm.Affix,
		TeamResonanceSkin: rm.TeamResonanceSkin,
		SettlementURL:     strings.TrimRight(s.cfg.PublicSelfURL, "/") + "/internal/settlement",
		Players:           players,
	}
	membersSnap := append([]RoomMember(nil), rm.Members...)
	s.mu.Unlock()

	rawBody, _ := json.Marshal(createPayload)
	httpReq, err := http.NewRequest(http.MethodPost, strings.TrimRight(s.cfg.BattleInternalURL, "/")+"/internal/rooms/create", bytes.NewReader(rawBody))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: err.Error()})
		return
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-LH-Signature", signBytes(s.cfg.SharedSecret, rawBody))
	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "battle server unreachable: " + err.Error()})
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		writeJSON(w, http.StatusBadGateway, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: fmt.Sprintf("battle create failed (%d): %s", resp.StatusCode, string(msg))})
		return
	}

	s.mu.Lock()
	rm.Status = "in_battle"
	s.mu.Unlock()

	exp := time.Now().Add(20 * time.Minute).Unix()
	tickets := make([]MemberTicket, 0, len(membersSnap))
	myTicket := ""
	for _, m := range membersSnap {
		tk, _ := signTicket(s.cfg.SharedSecret, ticketClaims{
			RoomID:       rm.RoomID,
			UserID:       m.UserID,
			Nickname:     m.Nickname,
			HeroID:       m.HeroID,
			BubbleSkinID: m.BubbleSkinID,
			OutfitID:     m.OutfitID,
			TeamID:       m.TeamID,
			ExpUnix:      exp,
		})
		tickets = append(tickets, MemberTicket{UserID: m.UserID, Ticket: tk})
		if m.UserID == u.UserID {
			myTicket = tk
		}
	}

	writeJSON(w, http.StatusOK, struct {
		OK                bool           `json:"ok"`
		RoomID            string         `json:"room_id"`
		BattleWSURL       string         `json:"battle_ws_url"`
		Ticket            string         `json:"ticket"`
		MemberTickets     []MemberTicket `json:"member_tickets"`
		TeamResonanceSkin string         `json:"team_resonance_skin"`
		HostSharedDLC     bool           `json:"host_shared_dlc"`
	}{
		OK:                true,
		RoomID:            rm.RoomID,
		BattleWSURL:       strings.TrimRight(s.cfg.BattlePublicWSURL, "/") + "/ws",
		Ticket:            myTicket,
		MemberTickets:     tickets,
		TeamResonanceSkin: rm.TeamResonanceSkin,
		HostSharedDLC:     rm.HostSharedDLC,
	})
}

func (s *Service) handleRoomReconnect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RoomID string `json:"room_id"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req)

	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.authUserLocked(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "unauthorized"})
		return
	}
	rm, exists := s.rooms[req.RoomID]
	if !exists || rm.Status != "in_battle" {
		writeJSON(w, http.StatusNotFound, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "active battle room not found"})
		return
	}
	for _, m := range rm.Members {
		if m.UserID == u.UserID {
			tk, _ := signTicket(s.cfg.SharedSecret, ticketClaims{
				RoomID:       rm.RoomID,
				UserID:       m.UserID,
				Nickname:     m.Nickname,
				HeroID:       m.HeroID,
				BubbleSkinID: m.BubbleSkinID,
				OutfitID:     m.OutfitID,
				TeamID:       m.TeamID,
				ExpUnix:      time.Now().Add(20 * time.Minute).Unix(),
			})
			writeJSON(w, http.StatusOK, struct {
				OK          bool   `json:"ok"`
				RoomID      string `json:"room_id"`
				BattleWSURL string `json:"battle_ws_url"`
				Ticket      string `json:"ticket"`
			}{
				OK:          true,
				RoomID:      rm.RoomID,
				BattleWSURL: strings.TrimRight(s.cfg.BattlePublicWSURL, "/") + "/ws",
				Ticket:      tk,
			})
			return
		}
	}
	writeJSON(w, http.StatusForbidden, struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	}{OK: false, Message: "user not in room"})
}

func (s *Service) handleSettlement(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "read failed"})
		return
	}
	if !verifyBytes(s.cfg.SharedSecret, body, r.Header.Get("X-LH-Signature")) {
		writeJSON(w, http.StatusUnauthorized, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "invalid signature"})
		return
	}
	var payload SettlementPayload
	if err := json.Unmarshal(body, &payload); err != nil || payload.RoomID == "" {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "invalid settlement payload"})
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settledRooms[payload.RoomID] {
		writeJSON(w, http.StatusOK, struct {
			OK         bool `json:"ok"`
			Idempotent bool `json:"idempotent"`
		}{OK: true, Idempotent: true})
		return
	}
	s.settledRooms[payload.RoomID] = true
	if rm, ok := s.rooms[payload.RoomID]; ok {
		rm.Status = "finished"
	}
	for _, ps := range payload.Players {
		u, ok := s.users[ps.UserID]
		if !ok {
			continue
		}
		u.MatchesPlayed++
		if ps.Won {
			u.MatchesWon++
		}
		u.TotalKills += ps.Kills
		u.TotalRescues += ps.Rescues
		u.PassXP += ps.PassXP
		u.CosmeticCoins += ps.CoinsEarned
	}
	_ = s.persistLocked()

	writeJSON(w, http.StatusOK, struct {
		OK         bool `json:"ok"`
		Idempotent bool `json:"idempotent"`
	}{OK: true, Idempotent: false})
}
