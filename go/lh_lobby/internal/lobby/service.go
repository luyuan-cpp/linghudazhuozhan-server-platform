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
	"github.com/luyuan-cpp/linghudazhuozhan-server-platform/go/lh_lobby/internal/quota"
)

// All HTTP payloads use Unity JsonUtility-compatible flat arrays (no dynamic maps).

type PassProgress struct {
	PassID          string `json:"pass_id"`
	XP              int    `json:"xp"`
	Unlocked        bool   `json:"unlocked"`
	ClaimedFreeLvls []int  `json:"claimed_free_lvls"`
	ClaimedPremLvls []int  `json:"claimed_prem_lvls"`
}

type CompanionProgress struct {
	CompanionID string `json:"companion_id"`
	Matches     int    `json:"matches"`
	Stage       int    `json:"stage"` // 1 = juvenile (幼体), 2 = adult (成年, >=3 matches, 0 combat bonus)
}

type UserProfile struct {
	TutorialDone           bool                `json:"tutorial_done"`
	UserID                 string              `json:"user_id"`
	Nickname               string              `json:"nickname"`
	Platform               string              `json:"platform"`
	SaveVersion            int                 `json:"save_version"`
	SelectedHeroID         string              `json:"selected_hero_id"`
	EquippedBubble         string              `json:"equipped_bubble"`
	EquippedOutfit         string              `json:"equipped_outfit"`
	EquippedResonance      string              `json:"equipped_resonance"`
	EquippedFrame          string              `json:"equipped_frame"`
	EquippedCompanion      string              `json:"equipped_companion"`
	EquippedMountSkin      string              `json:"equipped_mount_skin"`
	EquippedDye            string              `json:"equipped_dye"`
	CompetitiveClarityMode bool                `json:"competitive_clarity_mode"`
	JadeBalance            int                 `json:"jade_balance"`
	CosmeticCoins          int                 `json:"cosmetic_coins"`
	OwnedItems             []string            `json:"owned_items"`
	AdFreeCardOwned        bool                `json:"ad_free_card_owned"`
	ActivePassID           string              `json:"active_pass_id"`
	PassUnlocked           bool                `json:"pass_unlocked"`
	PassXP                 int                 `json:"pass_xp"`
	ClaimedFreeLvls        []int               `json:"claimed_free_lvls"`
	ClaimedPremLvls        []int               `json:"claimed_prem_lvls"`
	PassProgresses         []PassProgress      `json:"pass_progresses"`
	CompanionProgresses    []CompanionProgress `json:"companion_progresses"`
	TrialItemID            string              `json:"trial_item_id"`
	TrialExpiresUnix       int64               `json:"trial_expires_unix"`
	TrialUsedItems         []string            `json:"trial_used_items"`
	SingleMatchTrialItem   string              `json:"single_match_trial_item"`
	PartyPassExpiresUnix   int64               `json:"party_pass_expires_unix"`
	PartyTrialWeekKey      string              `json:"party_trial_week_key"`
	PartyTrialUsed         int                 `json:"party_trial_used"`
	SwornPartnerID         string              `json:"sworn_partner_id"`
	FireworkStock          int                 `json:"firework_stock"`
	GoldenScrollStock      int                 `json:"golden_scroll_stock"`
	FireworkGiftWeekKey    string              `json:"firework_gift_week_key"`
	FireworkGiftCoins      int                 `json:"firework_gift_coins"`
	WeeklyAdWeekKey        string              `json:"weekly_ad_week_key"`
	WeeklyAdClaims         int                 `json:"weekly_ad_claims"`
	SeasonTerm             int                 `json:"season_term"`
	SeasonPoints           int                 `json:"season_points"`
	UnlockedBadges         []string            `json:"unlocked_badges"`
	RetroTargetSeasonID    string              `json:"retro_target_season_id"`
	RetroPoints            int                 `json:"retro_points"`
	ReservoirCoins         int                 `json:"reservoir_coins"`
	MatchesPlayed          int                 `json:"matches_played"`
	MatchesWon             int                 `json:"matches_won"`
	TotalKills             int                 `json:"total_kills"`
	TotalRescues           int                 `json:"total_rescues"`
	LastLoginUnix          int64               `json:"last_login_unix"`
}

type RoomMember struct {
	UserID         string `json:"user_id"`
	Nickname       string `json:"nickname"`
	HeroID         string `json:"hero_id"`
	BubbleSkinID   string `json:"bubble_skin_id"`
	OutfitID       string `json:"outfit_id"`
	ResonanceID    string `json:"resonance_id"`
	CompanionID    string `json:"companion_id"`
	CompanionStage int    `json:"companion_stage"`
	MountSkinID    string `json:"mount_skin_id"`
	DyeID          string `json:"dye_id"`
	SwornPartnerID string `json:"sworn_partner_id"`
	TeamID         int    `json:"team_id"`
	Ready          bool   `json:"ready"`
}

type LobbyRoom struct {
	Practice          *Challenge `json:"practice,omitempty"`
	Round             int        `json:"round,omitempty"`
	JadeWins          int        `json:"jade_wins,omitempty"`
	RedWins           int        `json:"red_wins,omitempty"`
	Draws             int        `json:"draws,omitempty"`
	nextRoomID        string
	rematchUntil      int64
	declined          bool
	rematchJoined     map[string]bool
	TwoVsTwo          bool         `json:"two_vs_two,omitempty"`
	TeamRevision      int          `json:"team_revision,omitempty"`
	RoomCode          string       `json:"room_code,omitempty"`
	InviteExpiresAt   int64        `json:"invite_expires_at,omitempty"`
	RoomID            string       `json:"room_id"`
	HostUserID        string       `json:"host_user_id"`
	Mode              string       `json:"mode"`
	MapID             string       `json:"map_id"`
	Affix             string       `json:"affix"`
	SecondaryAffix    string       `json:"secondary_affix"`
	ExpeditionChapter string       `json:"expedition_chapter"`
	Status            string       `json:"status"` // waiting, in_battle, finished
	TeamResonanceSkin string       `json:"team_resonance_skin"`
	HostSharedDLC     bool         `json:"host_shared_dlc"`
	GoldenDuelPending bool         `json:"golden_duel_pending"`
	GoldenDuelActive  bool         `json:"golden_duel_active"`
	PublicDuelTitle   string       `json:"public_duel_title"`
	BotDifficulty     string       `json:"bot_difficulty"`
	FireworkCount     int          `json:"firework_count"`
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
	UserID         string `json:"user_id"`
	Nickname       string `json:"nickname"`
	HeroID         string `json:"hero_id"`
	BubbleSkinID   string `json:"bubble_skin_id"`
	OutfitID       string `json:"outfit_id"`
	CompanionID    string `json:"companion_id"`
	CompanionStage int    `json:"companion_stage"`
	MountSkinID    string `json:"mount_skin_id"`
	DyeID          string `json:"dye_id"`
	SwornPartnerID string `json:"sworn_partner_id"`
	TeamID         int    `json:"team_id"`
}

type battleCreateReq struct {
	Practice          *Challenge           `json:"practice,omitempty"`
	RoomID            string               `json:"room_id"`
	Mode              string               `json:"mode"`
	MapID             string               `json:"map_id"`
	Affix             string               `json:"affix"`
	SecondaryAffix    string               `json:"secondary_affix"`
	ExpeditionChapter string               `json:"expedition_chapter"`
	TeamResonanceSkin string               `json:"team_resonance_skin"`
	GoldenDuelActive  bool                 `json:"golden_duel_active"`
	PublicDuelTitle   string               `json:"public_duel_title"`
	BotDifficulty     string               `json:"bot_difficulty"`
	PuzzleID          string               `json:"puzzle_id"`
	PuzzleSpecRev     int                  `json:"puzzle_spec_rev"`
	IsAuthorVerify    bool                 `json:"is_author_verify"`
	WorkshopTileTheme string               `json:"workshop_tile_theme"`
	BubbleLimit       int                  `json:"bubble_limit"`
	CustomCrates      []GridCoord          `json:"custom_crates"`
	CustomWalls       []GridCoord          `json:"custom_walls"`
	SettlementURL     string               `json:"settlement_url"`
	Players           []battleCreatePlayer `json:"players"`
}

type SettlementPlayer struct {
	UserID       string `json:"user_id"`
	TeamID       int    `json:"team_id"`
	HeroID       string `json:"hero_id"`
	CompanionID  string `json:"companion_id"`
	Won          bool   `json:"won"`
	Kills        int    `json:"kills"`
	Rescues      int    `json:"rescues"`
	BondRescues  int    `json:"bond_rescues"`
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
	ExpeditionChapter   string             `json:"expedition_chapter"`
	PuzzleID            string             `json:"puzzle_id"`
	PuzzleSpecRev       int                `json:"puzzle_spec_rev"`
	IsAuthorVerify      bool               `json:"is_author_verify"`
	WinnerTeam          int                `json:"winner_team"`
	DurationSec         int                `json:"duration_sec"`
	TeamResonanceActive bool               `json:"team_resonance_active"`
	GoldenDuelActive    bool               `json:"golden_duel_active"`
	FireworksCast       int                `json:"fireworks_cast"`
	Players             []SettlementPlayer `json:"players"`
}

type Config struct {
	Channels          Channels
	SharedSecret      string
	BattleInternalURL string
	BattlePublicWSURL string
	PublicSelfURL     string
	StateFile         string
}

const (
	sessionTokenTTLSec  = 7 * 24 * 3600
	maxFireworksPerRoom = 5
)

type sessionToken struct {
	UserID    string
	ExpiresAt int64
}

type Service struct {
	limits        quota.Table
	cfg           Config
	catalog       fairplay.Catalog
	modeByID      map[string]fairplay.ModeDef
	itemByID      map[string]fairplay.ShopItem
	bundleByID    map[string]fairplay.BundleDef
	choiceBoxByID map[string]fairplay.ChoiceBoxDef
	chapterByID   map[string]fairplay.ExpeditionChapterDef
	passByID      map[string]fairplay.TravelPassDef
	affixByID     map[string]fairplay.AffixDef
	httpClient    *http.Client

	mu                sync.Mutex
	users             map[string]*UserProfile
	tokens            map[string]sessionToken // token -> session with TTL
	invites           map[string]*LobbyRoom
	nextInviteSweep   int64
	rooms             map[string]*LobbyRoom
	trialStarts       map[string]bool
	processedReceipts map[string]bool
	settledRooms      map[string]bool
	cupMatches        []CupMatch
	cupPredictions    []CupPrediction
	championShowcase  []ChampionShowcaseEntry
	puzzles           map[string]*WorkshopPuzzle
	challenges        map[string]savedChallenge
}

func NewService(cfg Config) (*Service, error) {
	cat := fairplay.DefaultCatalog()
	if err := cat.Validate(); err != nil {
		return nil, err
	}
	s := &Service{
		cfg:               cfg,
		catalog:           cat,
		modeByID:          make(map[string]fairplay.ModeDef, len(cat.Modes)),
		itemByID:          make(map[string]fairplay.ShopItem, len(cat.ShopItems)),
		bundleByID:        make(map[string]fairplay.BundleDef, len(cat.Bundles)),
		choiceBoxByID:     make(map[string]fairplay.ChoiceBoxDef, len(cat.ChoiceBoxes)),
		chapterByID:       make(map[string]fairplay.ExpeditionChapterDef, len(cat.ExpeditionChapters)),
		passByID:          make(map[string]fairplay.TravelPassDef, len(cat.TravelPass)),
		affixByID:         make(map[string]fairplay.AffixDef, len(cat.Affixes)),
		httpClient:        &http.Client{Timeout: 6 * time.Second},
		users:             make(map[string]*UserProfile),
		tokens:            make(map[string]sessionToken),
		invites:           make(map[string]*LobbyRoom),
		rooms:             make(map[string]*LobbyRoom),
		trialStarts:       make(map[string]bool),
		processedReceipts: make(map[string]bool),
		settledRooms:      make(map[string]bool),
		cupMatches:        defaultCupMatches(),
		cupPredictions:    []CupPrediction{},
		championShowcase:  defaultChampionShowcase(),
		puzzles:           make(map[string]*WorkshopPuzzle),
		challenges:        make(map[string]savedChallenge),
	}
	for _, dp := range defaultWorkshopPuzzles() {
		cp := dp
		s.puzzles[cp.PuzzleID] = &cp
	}
	for _, m := range cat.Modes {
		s.modeByID[m.ModeID] = m
	}
	for _, it := range cat.ShopItems {
		s.itemByID[it.ItemID] = it
	}
	for _, b := range cat.Bundles {
		s.bundleByID[b.BundleID] = b
	}
	for _, cb := range cat.ChoiceBoxes {
		s.choiceBoxByID[cb.BoxID] = cb
	}
	for _, ch := range cat.ExpeditionChapters {
		s.chapterByID[ch.ChapterID] = ch
	}
	for _, tp := range cat.TravelPass {
		s.passByID[tp.PassID] = tp
	}
	for _, af := range cat.Affixes {
		s.affixByID[af.AffixID] = af
	}
	st, err := loadStateFile(cfg.StateFile)
	if err != nil {
		return nil, err
	}
	if len(st.Users) > 0 && st.VerifiedAccounts != (cfg.Channels.Auth != nil) {
		return nil, fmt.Errorf("use separate state files for sandbox and verified accounts")
	}
	for i := range st.Users {
		u := st.Users[i]
		cp := u
		s.ensureProfileDefaultsLocked(&cp)
		s.users[cp.UserID] = &cp
	}
	for _, rc := range st.ProcessedReceipts {
		s.processedReceipts[rc] = true
	}
	for _, rm := range st.SettledRooms {
		s.settledRooms[rm] = true
	}
	if len(st.CupMatches) > 0 {
		s.cupMatches = st.CupMatches
	}
	if len(st.CupPredictions) > 0 {
		s.cupPredictions = st.CupPredictions
	}
	if len(st.ChampionShowcase) > 0 {
		s.championShowcase = st.ChampionShowcase
	}
	for k, v := range st.Challenges {
		s.challenges[k] = v
	}
	for i := range st.Puzzles {
		cp := st.Puzzles[i]
		s.puzzles[cp.PuzzleID] = &cp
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
	puzzles := make([]WorkshopPuzzle, 0, len(s.puzzles))
	for _, p := range s.puzzles {
		puzzles = append(puzzles, *p)
	}
	sort.Slice(puzzles, func(i, j int) bool { return puzzles[i].PuzzleID < puzzles[j].PuzzleID })
	return saveStateAtomic(s.cfg.StateFile, PersistedState{
		VerifiedAccounts:  s.cfg.Channels.Auth != nil,
		Users:             users,
		ProcessedReceipts: receipts,
		SettledRooms:      rooms,
		CupMatches:        s.cupMatches,
		CupPredictions:    s.cupPredictions,
		ChampionShowcase:  s.championShowcase,
		Puzzles:           puzzles,
		Challenges:        s.challenges,
	})
}

func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/api/v1/catalog", s.handleCatalog)
	mux.HandleFunc("/api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("/api/v1/profile", s.handleProfile)
	mux.HandleFunc("/api/v1/profile/save", s.handleProfileSave)
	// Keep unverified economics disabled at the route, independent of client UI.
	protect := func(blocked bool, fn http.HandlerFunc) http.HandlerFunc {
		if !blocked {
			return fn
		}
		return func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "message": "channel verification unavailable"})
		}
	}
	mux.HandleFunc("/api/v1/shop/purchase", protect(s.cfg.Channels.BlockPurchases, s.handleShopPurchase))
	mux.HandleFunc("/api/v1/ads/reward", protect(s.cfg.Channels.BlockAds, s.handleAdReward))
	mux.HandleFunc("/api/v1/pass/select", s.handlePassSelect)
	mux.HandleFunc("/api/v1/pass/unlock", protect(s.cfg.Channels.BlockPurchases, s.handlePassUnlock))
	mux.HandleFunc("/api/v1/pass/claim", s.handlePassClaim)
	mux.HandleFunc("/api/v1/reservoir/claim", s.handleReservoirClaim)
	mux.HandleFunc("/api/v1/wardrobe/trial", s.handleWardrobeTrial)
	mux.HandleFunc("/api/v1/wardrobe/outfit_code", s.handleOutfitCode)
	mux.HandleFunc("/api/v1/wardrobe/copy_outfit", protect(s.cfg.Channels.BlockPurchases, s.handleCopyOutfit))
	mux.HandleFunc("/api/v1/social/pact", s.handleSwornPact)
	mux.HandleFunc("/api/v1/season/state", s.handleSeasonState)
	mux.HandleFunc("/api/v1/season/retro_target", s.handleSeasonRetroTarget)
	mux.HandleFunc("/api/v1/cup/state", s.handleCupState)
	mux.HandleFunc("/api/v1/cup/predict", s.handleCupPredict)
	mux.HandleFunc("/api/v1/cup/showcase_register", s.handleCupShowcaseRegister)
	mux.HandleFunc("/api/v1/workshop/challenges", s.handleChallenges)
	mux.HandleFunc("/api/v1/workshop/mine", s.handleMyPuzzles)
	mux.HandleFunc("/api/v1/workshop/list", s.handleWorkshopList)
	mux.HandleFunc("/api/v1/workshop/save", s.handleWorkshopSave)
	mux.HandleFunc("/api/v1/workshop/play", s.handleWorkshopPlay)
	mux.HandleFunc("/api/v1/workshop/like", s.handleWorkshopLike)
	mux.HandleFunc("/api/v1/rooms/lookup", s.handleRoomQuery)
	mux.HandleFunc("/api/v1/rooms/status", s.handleRoomQuery)
	mux.HandleFunc("/api/v1/tutorial/complete", s.handleTutorial)
	mux.HandleFunc("/api/v1/rooms/create", s.handleRoomCreate)
	mux.HandleFunc("/api/v1/rooms/list", s.handleRoomList)
	mux.HandleFunc("/api/v1/rooms/join", s.handleRoomJoin)
	mux.HandleFunc("/api/v1/rooms/ready", s.handleRoomReady)
	mux.HandleFunc("/api/v1/rooms/rematch", s.handleRematch)
	mux.HandleFunc("/api/v1/rooms/partner", s.handleRoomPartner)
	mux.HandleFunc("/api/v1/rooms/leave", s.handleRoomLeave)
	mux.HandleFunc("/api/v1/rooms/firework", s.handleRoomFirework)
	mux.HandleFunc("/api/v1/rooms/start", s.handleRoomStart)
	mux.HandleFunc("/api/v1/rooms/reconnect", s.handleRoomReconnect)
	mux.HandleFunc("/internal/settlement", s.handleSettlement)
	return withCORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			now := time.Now()
			ip := quota.IP(r)
			allowed := s.limits.Take("ip/"+ip, now, 30, 100, 0)
			if allowed && r.URL.Path == "/api/v1/auth/login" {
				allowed = s.limits.Take("login/"+ip, now, 2, 12, 0)
			} else if allowed && r.Header.Get("Authorization") != "" {
				s.mu.Lock()
				user, ok := s.authUserLocked(r)
				s.mu.Unlock()
				if ok {
					allowed = s.limits.Take("user/"+user.UserID, now, 10, 40, 0)
					switch r.URL.Path {
					case "/api/v1/workshop/mine", "/api/v1/workshop/save":
						allowed = allowed && s.limits.Take("editor/"+user.UserID, now, 3, 15, 0)
					case "/api/v1/workshop/challenges", "/api/v1/workshop/play", "/api/v1/rooms/lookup", "/api/v1/rooms/join", "/api/v1/rooms/create":
						allowed = allowed && s.limits.Take("code-ip/"+ip, now, 4, 24, 0) && s.limits.Take("code-user/"+user.UserID, now, 1, 10, 0)
					}
				}
			}
			if !allowed {
				w.Header().Set("Retry-After", "1")
				writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "message": "request limit reached"})
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		}
		mux.ServeHTTP(w, r)
	}))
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
	st, ok := s.tokens[tok]
	if !ok {
		return nil, false
	}
	if time.Now().Unix() > st.ExpiresAt {
		delete(s.tokens, tok)
		return nil, false
	}
	u, ok := s.users[st.UserID]
	return u, ok
}

func truncateRunes(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen])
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

// isoWeekKey returns UTC+8 Monday 05:00 reset week key (zero daily-chore pressure).
func isoWeekKey(now time.Time) string {
	cst := time.FixedZone("CST", 8*3600)
	shifted := now.In(cst).Add(-5 * time.Hour)
	y, w := shifted.ISOWeek()
	return fmt.Sprintf("%04dW%02d", y, w)
}

func (s *Service) ensureProfileDefaultsLocked(u *UserProfile) {
	if u.OwnedItems == nil {
		u.OwnedItems = []string{}
	}
	if u.ClaimedFreeLvls == nil {
		u.ClaimedFreeLvls = []int{}
	}
	if u.ClaimedPremLvls == nil {
		u.ClaimedPremLvls = []int{}
	}
	if u.TrialUsedItems == nil {
		u.TrialUsedItems = []string{}
	}
	if u.CompanionProgresses == nil {
		u.CompanionProgresses = []CompanionProgress{}
	}
	if u.UnlockedBadges == nil {
		u.UnlockedBadges = []string{}
	}
	if u.ActivePassID == "" || func() bool { _, ok := s.passByID[u.ActivePassID]; return !ok }() {
		u.ActivePassID = s.catalog.TravelPass[0].PassID
	}
	if len(u.PassProgresses) == 0 {
		u.PassProgresses = []PassProgress{{
			PassID:          u.ActivePassID,
			XP:              u.PassXP,
			Unlocked:        u.PassUnlocked,
			ClaimedFreeLvls: append([]int(nil), u.ClaimedFreeLvls...),
			ClaimedPremLvls: append([]int(nil), u.ClaimedPremLvls...),
		}}
	}
	s.syncLegacyPassFieldsLocked(u)
}

func (s *Service) getOrCreatePassProgressLocked(u *UserProfile, passID string) *PassProgress {
	for i := range u.PassProgresses {
		if u.PassProgresses[i].PassID == passID {
			if u.PassProgresses[i].ClaimedFreeLvls == nil {
				u.PassProgresses[i].ClaimedFreeLvls = []int{}
			}
			if u.PassProgresses[i].ClaimedPremLvls == nil {
				u.PassProgresses[i].ClaimedPremLvls = []int{}
			}
			return &u.PassProgresses[i]
		}
	}
	u.PassProgresses = append(u.PassProgresses, PassProgress{
		PassID:          passID,
		ClaimedFreeLvls: []int{},
		ClaimedPremLvls: []int{},
	})
	return &u.PassProgresses[len(u.PassProgresses)-1]
}

func (s *Service) syncLegacyPassFieldsLocked(u *UserProfile) {
	pp := s.getOrCreatePassProgressLocked(u, u.ActivePassID)
	u.PassXP = pp.XP
	u.PassUnlocked = pp.Unlocked
	u.ClaimedFreeLvls = append([]int(nil), pp.ClaimedFreeLvls...)
	u.ClaimedPremLvls = append([]int(nil), pp.ClaimedPremLvls...)
}

func (s *Service) passMaxXP(pass fairplay.TravelPassDef) int {
	maxXP := 0
	for _, t := range pass.Tiers {
		if t.RequiredXP > maxXP {
			maxXP = t.RequiredXP
		}
	}
	return maxXP
}

// creditPassXPLocked adds XP strictly to ActivePassID; if full, rolls over to the next unmaxed volume.
func (s *Service) creditPassXPLocked(u *UserProfile, xp int) {
	if xp <= 0 {
		return
	}
	s.ensureProfileDefaultsLocked(u)
	curDef := s.passByID[u.ActivePassID]
	curProg := s.getOrCreatePassProgressLocked(u, u.ActivePassID)
	maxXP := s.passMaxXP(curDef)
	if curProg.XP < maxXP {
		curProg.XP += xp
		if curProg.XP > maxXP {
			overflow := curProg.XP - maxXP
			curProg.XP = maxXP
			// Auto-roll overflow to next unmaxed pass volume on the bookshelf
			for _, tp := range s.catalog.TravelPass {
				if tp.PassID == u.ActivePassID {
					continue
				}
				nextProg := s.getOrCreatePassProgressLocked(u, tp.PassID)
				nextMax := s.passMaxXP(tp)
				if nextProg.XP < nextMax {
					u.ActivePassID = tp.PassID
					nextProg.XP = min(nextMax, nextProg.XP+overflow)
					break
				}
			}
		}
	} else {
		for _, tp := range s.catalog.TravelPass {
			nextProg := s.getOrCreatePassProgressLocked(u, tp.PassID)
			nextMax := s.passMaxXP(tp)
			if nextProg.XP < nextMax {
				u.ActivePassID = tp.PassID
				nextProg.XP = min(nextMax, nextProg.XP+xp)
				break
			}
		}
	}
	s.syncLegacyPassFieldsLocked(u)
}

func (s *Service) companionStageLocked(u *UserProfile, companionID string) int {
	if companionID == "" {
		return 0
	}
	for _, cp := range u.CompanionProgresses {
		if cp.CompanionID == companionID {
			if cp.Stage >= 2 {
				return 2
			}
			return 1
		}
	}
	return 1
}

func (s *Service) creditCompanionMatchLocked(u *UserProfile, companionID string) {
	if companionID == "" || !hasString(u.OwnedItems, companionID) {
		return
	}
	for i := range u.CompanionProgresses {
		if u.CompanionProgresses[i].CompanionID == companionID {
			u.CompanionProgresses[i].Matches++
			if u.CompanionProgresses[i].Matches >= 3 {
				u.CompanionProgresses[i].Stage = 2
			}
			return
		}
	}
	u.CompanionProgresses = append(u.CompanionProgresses, CompanionProgress{
		CompanionID: companionID,
		Matches:     1,
		Stage:       1,
	})
}

func (s *Service) userCanEquipItemLocked(u *UserProfile, itemID string, nowUnix int64) bool {
	if itemID == "" {
		return true
	}
	if hasString(u.OwnedItems, itemID) {
		return true
	}
	if u.TrialItemID == itemID && u.TrialExpiresUnix > nowUnix {
		return true
	}
	if u.SingleMatchTrialItem == itemID {
		return true
	}
	return false
}

func (s *Service) buildRoomMemberLocked(u *UserProfile, teamID int, nowUnix int64) RoomMember {
	bubble := u.EquippedBubble
	outfit := u.EquippedOutfit
	resonance := u.EquippedResonance
	companion := u.EquippedCompanion
	mount := u.EquippedMountSkin
	dye := u.EquippedDye

	applyTemp := func(tempID string) {
		if tempID == "" {
			return
		}
		it, ok := s.itemByID[tempID]
		if !ok {
			return
		}
		switch it.Category {
		case "bubble_skin":
			bubble = tempID
		case "wardrobe":
			if it.HeroID == "" || it.HeroID == u.SelectedHeroID {
				outfit = tempID
			}
		case "room_resonance":
			resonance = tempID
		case "companion":
			companion = tempID
		case "mount_skin":
			mount = tempID
		case "dye_palette":
			dye = tempID
		}
	}
	if u.TrialItemID != "" && u.TrialExpiresUnix > nowUnix {
		applyTemp(u.TrialItemID)
	}
	if u.SingleMatchTrialItem != "" {
		applyTemp(u.SingleMatchTrialItem)
	}
	if !s.userCanEquipItemLocked(u, bubble, nowUnix) {
		bubble = ""
	}
	if !s.userCanEquipItemLocked(u, outfit, nowUnix) {
		outfit = ""
	}
	if !s.userCanEquipItemLocked(u, resonance, nowUnix) {
		resonance = ""
	}
	if !s.userCanEquipItemLocked(u, companion, nowUnix) {
		companion = ""
	}
	if !s.userCanEquipItemLocked(u, mount, nowUnix) {
		mount = ""
	}
	if !s.userCanEquipItemLocked(u, dye, nowUnix) {
		dye = ""
	}
	return RoomMember{
		UserID:         u.UserID,
		Nickname:       u.Nickname,
		HeroID:         u.SelectedHeroID,
		BubbleSkinID:   bubbleSkinNum(bubble),
		OutfitID:       outfit,
		ResonanceID:    resonance,
		CompanionID:    companion,
		CompanionStage: s.companionStageLocked(u, companion),
		MountSkinID:    mount,
		DyeID:          dye,
		SwornPartnerID: u.SwornPartnerID,
		TeamID:         teamID,
		Ready:          true,
	}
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
		Ticket   string `json:"channel_ticket"`
		AppID    string `json:"channel_app_id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "invalid json"})
		return
	}
	// A real SDK code must never create a local sandbox account. Older Unity clients
	// omit the optional app ID and still use the server's configured channel credentials.
	w.Header().Set("Cache-Control", "no-store")
	if req.Ticket != "" || req.AppID != "" {
		app, ok := s.cfg.Channels.apps[req.Platform]
		if s.cfg.Channels.Auth == nil || (req.AppID != "" && (!ok || req.AppID != app.id)) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "message": "channel unavailable"})
			return
		}
	}
	uid := truncateRunes(strings.TrimSpace(req.UserID), 64)
	starterJade := 1000
	if verifier := s.cfg.Channels.Auth; verifier != nil {
		verified, err := verifier.Exchange(r.Context(), req.Platform, req.Ticket)
		if err != nil || verified == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "message": "channel login failed"})
			return
		}
		uid = verified
		starterJade = 0
	} else if uid == "" {
		uid = "player_" + randHex(4)
	}
	nick := truncateRunes(strings.TrimSpace(req.Nickname), 24)
	if nick == "" {
		nick = truncateRunes(uid, 24)
	}
	platform := truncateRunes(strings.TrimSpace(req.Platform), 32)
	if platform == "" {
		platform = "pc_steam"
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	u, exists := s.users[uid]
	now := time.Now().Unix()
	if !exists {
		u = &UserProfile{
			UserID:              uid,
			Nickname:            nick,
			Platform:            platform,
			SaveVersion:         1,
			SelectedHeroID:      "guan_yu",
			JadeBalance:         starterJade,
			CosmeticCoins:       200,
			OwnedItems:          []string{},
			ActivePassID:        s.catalog.TravelPass[0].PassID,
			ClaimedFreeLvls:     []int{},
			ClaimedPremLvls:     []int{},
			TrialUsedItems:      []string{},
			CompanionProgresses: []CompanionProgress{},
			ReservoirCoins:      120, // Initial rolling returnee reservoir pool (no daily punishment)
			LastLoginUnix:       now,
		}
		s.ensureProfileDefaultsLocked(u)
		s.users[uid] = u
	} else {
		s.ensureProfileDefaultsLocked(u)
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
	if len(s.tokens) > 256 {
		for k, st := range s.tokens {
			if now > st.ExpiresAt {
				delete(s.tokens, k)
			}
		}
	}
	token := "lh_" + randHex(16)
	s.tokens[token] = sessionToken{UserID: uid, ExpiresAt: now + sessionTokenTTLSec}
	_ = s.persistLocked()

	writeJSON(w, http.StatusOK, struct {
		OK        bool        `json:"ok"`
		Token     string      `json:"token"`
		Profile   UserProfile `json:"profile"`
		Verified  bool        `json:"verified_channel"`
		ExpiresAt int64       `json:"expires_at"`
	}{OK: true, Token: token, Profile: *u, Verified: s.cfg.Channels.Auth != nil, ExpiresAt: now + sessionTokenTTLSec})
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
		ExpectedVersion        int    `json:"expected_version"`
		SelectedHeroID         string `json:"selected_hero_id"`
		EquippedBubble         string `json:"equipped_bubble"`
		EquippedOutfit         string `json:"equipped_outfit"`
		EquippedResonance      string `json:"equipped_resonance"`
		EquippedFrame          string `json:"equipped_frame"`
		EquippedCompanion      string `json:"equipped_companion"`
		EquippedMountSkin      string `json:"equipped_mount_skin"`
		EquippedDye            string `json:"equipped_dye"`
		CompetitiveClarityMode *bool  `json:"competitive_clarity_mode"`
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
	nowUnix := time.Now().Unix()
	if req.SelectedHeroID != "" {
		u.SelectedHeroID = req.SelectedHeroID
	}
	if s.userCanEquipItemLocked(u, req.EquippedBubble, nowUnix) {
		u.EquippedBubble = req.EquippedBubble
	}
	if s.userCanEquipItemLocked(u, req.EquippedOutfit, nowUnix) {
		u.EquippedOutfit = req.EquippedOutfit
	}
	if s.userCanEquipItemLocked(u, req.EquippedResonance, nowUnix) {
		u.EquippedResonance = req.EquippedResonance
	}
	if s.userCanEquipItemLocked(u, req.EquippedFrame, nowUnix) {
		u.EquippedFrame = req.EquippedFrame
	}
	if s.userCanEquipItemLocked(u, req.EquippedCompanion, nowUnix) {
		u.EquippedCompanion = req.EquippedCompanion
	}
	if s.userCanEquipItemLocked(u, req.EquippedMountSkin, nowUnix) {
		u.EquippedMountSkin = req.EquippedMountSkin
	}
	if s.userCanEquipItemLocked(u, req.EquippedDye, nowUnix) {
		u.EquippedDye = req.EquippedDye
	}
	if req.CompetitiveClarityMode != nil {
		u.CompetitiveClarityMode = *req.CompetitiveClarityMode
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
		ChoiceBoxID  string `json:"choice_box_id"`
		ChosenItemID string `json:"chosen_item_id"`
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
	var consumableItem fairplay.ShopItem
	isConsumable := false
	passDays := 0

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
		totalCost = (rawMissing*(100-b.DiscountPercent) + 99) / 100
	} else if req.ChoiceBoxID != "" {
		cb, exists := s.choiceBoxByID[req.ChoiceBoxID]
		if !exists {
			writeJSON(w, http.StatusNotFound, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "choice box not found"})
			return
		}
		if cb.CombatBonus != 0 || cb.IsGacha {
			writeJSON(w, http.StatusForbidden, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "fairplay violation"})
			return
		}
		if !hasString(cb.CandidateIDs, req.ChosenItemID) {
			writeJSON(w, http.StatusBadRequest, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "chosen_item_id not in choice box candidates"})
			return
		}
		if hasString(recipient.OwnedItems, req.ChosenItemID) {
			writeJSON(w, http.StatusBadRequest, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "chosen item already owned"})
			return
		}
		totalCost = cb.PriceJade
		grantIDs = []string{req.ChosenItemID}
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
		if recipient != buyer && (!it.Giftable || it.Consumable || it.PassDays > 0) {
			writeJSON(w, http.StatusBadRequest, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "item is not giftable"})
			return
		}
		if it.Consumable {
			isConsumable = true
			consumableItem = it
		} else if it.PassDays > 0 {
			passDays = it.PassDays
		} else if hasString(recipient.OwnedItems, it.ItemID) {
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

	if passDays > 0 {
		now := time.Now().Unix()
		base := now
		if recipient.PartyPassExpiresUnix > base {
			base = recipient.PartyPassExpiresUnix
		}
		maxCap := now + 180*86400
		if base+int64(passDays)*86400 > maxCap {
			writeJSON(w, http.StatusBadRequest, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "party host pass stack cap (180 days) exceeded"})
			return
		}
		buyer.JadeBalance -= totalCost
		recipient.PartyPassExpiresUnix = base + int64(passDays)*86400
	} else if isConsumable {
		buyer.JadeBalance -= totalCost
		switch consumableItem.ItemID {
		case "item_celebration_firework":
			recipient.FireworkStock++
		case "item_golden_duel_scroll":
			recipient.GoldenScrollStock++
		}
	} else {
		buyer.JadeBalance -= totalCost
		for _, id := range grantIDs {
			if !hasString(recipient.OwnedItems, id) {
				recipient.OwnedItems = append(recipient.OwnedItems, id)
			}
			if id == "perm_ad_free_card" {
				recipient.AdFreeCardOwned = true
			}
		}
		sort.Strings(recipient.OwnedItems)
	}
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
		AdType       string `json:"ad_type"` // MUST be "voluntary_rewarded"
		AdSlot       string `json:"ad_slot"` // "", "cosmetic_coins", "trial_skin_1match", "coop_revive_once"
		TargetItemID string `json:"target_item_id"`
		Mode         string `json:"mode"`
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
	slot := strings.TrimSpace(req.AdSlot)
	if slot == "" {
		slot = "cosmetic_coins"
	}
	if slot == "coop_revive_once" && req.Mode != "coop_expedition" {
		writeJSON(w, http.StatusForbidden, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "coop_revive_once is strictly forbidden in PVP modes"})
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
	const weeklyAdCap = 14
	wk := isoWeekKey(time.Now())
	if u.WeeklyAdWeekKey != wk {
		u.WeeklyAdWeekKey = wk
		u.WeeklyAdClaims = 0
	}
	if u.WeeklyAdClaims >= weeklyAdCap {
		writeJSON(w, http.StatusTooManyRequests, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "weekly voluntary ad limit (14/week) reached"})
		return
	}

	rewardCoins := 0
	trialGranted := ""
	reviveGranted := false

	switch slot {
	case "cosmetic_coins":
		rewardCoins = 50
		u.CosmeticCoins += rewardCoins
	case "trial_skin_1match":
		it, exists := s.itemByID[req.TargetItemID]
		if !exists || !it.TrialEligible || it.CombatBonus != 0 {
			writeJSON(w, http.StatusBadRequest, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "target item is not eligible for 1-match cosmetic trial"})
			return
		}
		if hasString(u.OwnedItems, it.ItemID) {
			writeJSON(w, http.StatusBadRequest, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "item already permanently owned"})
			return
		}
		if u.SingleMatchTrialItem != "" {
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "message": "a trial is already pending"})
			return
		}
		u.SingleMatchTrialItem = it.ItemID
		trialGranted = it.ItemID
	case "coop_revive_once":
		reviveGranted = true
	default:
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "unknown ad_slot"})
		return
	}
	u.WeeklyAdClaims++
	_ = s.persistLocked()

	writeJSON(w, http.StatusOK, struct {
		OK            bool        `json:"ok"`
		AdSlot        string      `json:"ad_slot"`
		AdSkipped     bool        `json:"ad_skipped"`
		CoinsGranted  int         `json:"coins_granted"`
		TrialGranted  string      `json:"trial_granted"`
		ReviveGranted bool        `json:"revive_granted"`
		WeeklyUsed    int         `json:"weekly_used"`
		WeeklyCap     int         `json:"weekly_cap"`
		CombatBonus   int         `json:"combat_bonus"`
		Profile       UserProfile `json:"profile"`
	}{
		OK:            true,
		AdSlot:        slot,
		AdSkipped:     u.AdFreeCardOwned,
		CoinsGranted:  rewardCoins,
		TrialGranted:  trialGranted,
		ReviveGranted: reviveGranted,
		WeeklyUsed:    u.WeeklyAdClaims,
		WeeklyCap:     weeklyAdCap,
		CombatBonus:   0,
		Profile:       *u,
	})
}

func (s *Service) handlePassSelect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	var req struct {
		PassID string `json:"pass_id"`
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
	pass, exists := s.passByID[req.PassID]
	if !exists {
		writeJSON(w, http.StatusNotFound, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "travel pass volume not found"})
		return
	}
	s.ensureProfileDefaultsLocked(u)
	u.ActivePassID = pass.PassID
	s.getOrCreatePassProgressLocked(u, pass.PassID)
	s.syncLegacyPassFieldsLocked(u)
	_ = s.persistLocked()

	writeJSON(w, http.StatusOK, struct {
		OK           bool        `json:"ok"`
		ActivePassID string      `json:"active_pass_id"`
		NeverExpires bool        `json:"never_expires"`
		Profile      UserProfile `json:"profile"`
	}{OK: true, ActivePassID: u.ActivePassID, NeverExpires: pass.NeverExpires, Profile: *u})
}

func (s *Service) handlePassUnlock(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	var req struct {
		PassID string `json:"pass_id"`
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
	s.ensureProfileDefaultsLocked(u)
	targetID := strings.TrimSpace(req.PassID)
	if targetID == "" {
		targetID = u.ActivePassID
	}
	pass, exists := s.passByID[targetID]
	if !exists {
		writeJSON(w, http.StatusNotFound, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "travel pass volume not found"})
		return
	}
	prog := s.getOrCreatePassProgressLocked(u, pass.PassID)
	if !prog.Unlocked {
		if u.JadeBalance < pass.PriceJade {
			writeJSON(w, http.StatusPaymentRequired, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "insufficient jade balance"})
			return
		}
		u.JadeBalance -= pass.PriceJade
		prog.Unlocked = true
		s.syncLegacyPassFieldsLocked(u)
		_ = s.persistLocked()
	}
	writeJSON(w, http.StatusOK, struct {
		OK           bool        `json:"ok"`
		PassID       string      `json:"pass_id"`
		NeverExpires bool        `json:"never_expires"`
		Profile      UserProfile `json:"profile"`
	}{OK: true, PassID: pass.PassID, NeverExpires: pass.NeverExpires, Profile: *u})
}

func (s *Service) handlePassClaim(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	var req struct {
		PassID string `json:"pass_id"`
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
	s.ensureProfileDefaultsLocked(u)
	targetID := strings.TrimSpace(req.PassID)
	if targetID == "" {
		targetID = u.ActivePassID
	}
	pass, exists := s.passByID[targetID]
	if !exists {
		writeJSON(w, http.StatusNotFound, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "travel pass volume not found"})
		return
	}
	prog := s.getOrCreatePassProgressLocked(u, pass.PassID)
	grantedCoins := 0
	var grantedItems []string
	for _, tier := range pass.Tiers {
		if prog.XP < tier.RequiredXP {
			continue
		}
		if !hasInt(prog.ClaimedFreeLvls, tier.Level) {
			prog.ClaimedFreeLvls = append(prog.ClaimedFreeLvls, tier.Level)
			u.CosmeticCoins += tier.FreeCoins
			grantedCoins += tier.FreeCoins
		}
		if prog.Unlocked && !hasInt(prog.ClaimedPremLvls, tier.Level) {
			prog.ClaimedPremLvls = append(prog.ClaimedPremLvls, tier.Level)
			u.CosmeticCoins += tier.PremiumCoins
			grantedCoins += tier.PremiumCoins
			if tier.PremiumItemID != "" && !hasString(u.OwnedItems, tier.PremiumItemID) {
				u.OwnedItems = append(u.OwnedItems, tier.PremiumItemID)
				grantedItems = append(grantedItems, tier.PremiumItemID)
			}
		}
	}
	sort.Ints(prog.ClaimedFreeLvls)
	sort.Ints(prog.ClaimedPremLvls)
	sort.Strings(u.OwnedItems)
	s.syncLegacyPassFieldsLocked(u)
	_ = s.persistLocked()

	writeJSON(w, http.StatusOK, struct {
		OK           bool        `json:"ok"`
		PassID       string      `json:"pass_id"`
		NeverExpires bool        `json:"never_expires"`
		GrantedCoins int         `json:"granted_coins"`
		GrantedItems []string    `json:"granted_items"`
		Profile      UserProfile `json:"profile"`
	}{
		OK:           true,
		PassID:       pass.PassID,
		NeverExpires: true,
		GrantedCoins: grantedCoins,
		GrantedItems: grantedItems,
		Profile:      *u,
	})
}

func (s *Service) handleWardrobeTrial(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	var req struct {
		ItemID string `json:"item_id"`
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
	it, exists := s.itemByID[req.ItemID]
	if !exists || !it.TrialEligible || it.CombatBonus != 0 {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "item is not eligible for single-match free trial"})
		return
	}
	if hasString(u.OwnedItems, it.ItemID) {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "item already permanently owned"})
		return
	}
	now := time.Now()
	nowUnix := now.Unix()
	if u.SingleMatchTrialItem != "" {
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "message": "a trial is already pending"})
		return
	}
	usedPartyQuota := false
	if hasString(u.TrialUsedItems, it.ItemID) {
		// Allow repeat single-match trial if active Party Host Pass has remaining weekly quota (3/week).
		if u.PartyPassExpiresUnix <= nowUnix {
			writeJSON(w, http.StatusConflict, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "free single-match trial for this item already used"})
			return
		}
		wk := isoWeekKey(now)
		if u.PartyTrialWeekKey != wk {
			u.PartyTrialWeekKey = wk
			u.PartyTrialUsed = 0
		}
		if u.PartyTrialUsed >= 3 {
			writeJSON(w, http.StatusTooManyRequests, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "party host weekly trial quota (3/week) exhausted"})
			return
		}
		u.PartyTrialUsed++
		usedPartyQuota = true
	} else {
		u.TrialUsedItems = append(u.TrialUsedItems, it.ItemID)
		sort.Strings(u.TrialUsedItems)
	}
	// Strictly temporary: never inserts into OwnedItems.
	u.SingleMatchTrialItem = it.ItemID
	_ = s.persistLocked()

	writeJSON(w, http.StatusOK, struct {
		OK               bool        `json:"ok"`
		TrialItemID      string      `json:"trial_item_id"`
		TrialExpiresUnix int64       `json:"trial_expires_unix"`
		UsedPartyQuota   bool        `json:"used_party_quota"`
		PermanentGranted bool        `json:"permanent_granted"`
		Profile          UserProfile `json:"profile"`
	}{
		OK:               true,
		TrialItemID:      u.SingleMatchTrialItem,
		TrialExpiresUnix: 0,
		UsedPartyQuota:   usedPartyQuota,
		PermanentGranted: false,
		Profile:          *u,
	})
}

func (s *Service) handleOutfitCode(w http.ResponseWriter, r *http.Request) {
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
	code := fmt.Sprintf("LH1:%s|%s|%s|%s|%s|%s|%s",
		u.SelectedHeroID,
		u.EquippedBubble,
		u.EquippedOutfit,
		u.EquippedCompanion,
		u.EquippedMountSkin,
		u.EquippedDye,
		u.EquippedResonance,
	)
	writeJSON(w, http.StatusOK, struct {
		OK         bool   `json:"ok"`
		OutfitCode string `json:"outfit_code"`
	}{OK: true, OutfitCode: code})
}

func (s *Service) handleCopyOutfit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	var req struct {
		OutfitCode      string `json:"outfit_code"`
		ConfirmPurchase bool   `json:"confirm_purchase"`
		ReceiptID       string `json:"receipt_id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "invalid json"})
		return
	}
	if !strings.HasPrefix(req.OutfitCode, "LH1:") {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "invalid outfit_code prefix"})
		return
	}
	parts := strings.Split(strings.TrimPrefix(req.OutfitCode, "LH1:"), "|")
	if len(parts) != 7 {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "invalid outfit_code format"})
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
	if req.ConfirmPurchase && req.ReceiptID != "" && s.processedReceipts[req.ReceiptID] {
		writeJSON(w, http.StatusOK, struct {
			OK         bool        `json:"ok"`
			Idempotent bool        `json:"idempotent"`
			Profile    UserProfile `json:"profile"`
		}{OK: true, Idempotent: true, Profile: *u})
		return
	}

	heroID, bubbleID, outfitID, compID, mountID, dyeID, resID := parts[0], parts[1], parts[2], parts[3], parts[4], parts[5], parts[6]
	slotIDs := []string{bubbleID, outfitID, compID, mountID, dyeID, resID}
	missing := []string{}
	rawMissing := 0
	for _, id := range slotIDs {
		if id == "" {
			continue
		}
		it, exists := s.itemByID[id]
		if !exists || it.CombatBonus != 0 || it.IsGacha || it.Consumable || it.PassDays > 0 {
			writeJSON(w, http.StatusBadRequest, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "outfit_code contains invalid item: " + id})
			return
		}
		if !hasString(u.OwnedItems, id) && !hasString(missing, id) {
			missing = append(missing, id)
			rawMissing += it.PriceJade
		}
	}
	// Steam-style 85% completion discount on missing items (ceil to avoid 0-jade loophole).
	discountPrice := 0
	if rawMissing > 0 {
		discountPrice = (rawMissing*85 + 99) / 100
	}

	if !req.ConfirmPurchase {
		writeJSON(w, http.StatusOK, struct {
			OK           bool     `json:"ok"`
			PreviewOnly  bool     `json:"preview_only"`
			MissingItems []string `json:"missing_items"`
			OriginalJade int      `json:"original_jade"`
			DiscountJade int      `json:"discount_jade"`
			DiscountPct  int      `json:"discount_percent"`
			CombatBonus  int      `json:"combat_bonus"`
		}{
			OK:           true,
			PreviewOnly:  true,
			MissingItems: missing,
			OriginalJade: rawMissing,
			DiscountJade: discountPrice,
			DiscountPct:  15,
			CombatBonus:  0,
		})
		return
	}

	if u.JadeBalance < discountPrice {
		writeJSON(w, http.StatusPaymentRequired, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "insufficient jade balance"})
		return
	}
	u.JadeBalance -= discountPrice
	for _, id := range missing {
		u.OwnedItems = append(u.OwnedItems, id)
	}
	sort.Strings(u.OwnedItems)
	if heroID != "" {
		u.SelectedHeroID = heroID
	}
	u.EquippedBubble = bubbleID
	u.EquippedOutfit = outfitID
	u.EquippedCompanion = compID
	u.EquippedMountSkin = mountID
	u.EquippedDye = dyeID
	u.EquippedResonance = resID
	u.SaveVersion++
	if req.ReceiptID != "" {
		s.processedReceipts[req.ReceiptID] = true
	}
	_ = s.persistLocked()

	writeJSON(w, http.StatusOK, struct {
		OK           bool        `json:"ok"`
		ChargedJade  int         `json:"charged_jade"`
		GrantedItems []string    `json:"granted_items"`
		CombatBonus  int         `json:"combat_bonus"`
		Profile      UserProfile `json:"profile"`
	}{
		OK:           true,
		ChargedJade:  discountPrice,
		GrantedItems: missing,
		CombatBonus:  0,
		Profile:      *u,
	})
}

func (s *Service) handleSwornPact(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	var req struct {
		PartnerUserID string `json:"partner_user_id"`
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
	if !hasString(u.OwnedItems, "pact_sworn_bond") {
		writeJSON(w, http.StatusForbidden, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "pact_sworn_bond required (only 1 player needs to own it)"})
		return
	}
	partnerID := strings.TrimSpace(req.PartnerUserID)
	if partnerID == "" || partnerID == u.UserID {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "invalid partner_user_id"})
		return
	}
	partner, exists := s.users[partnerID]
	if !exists {
		writeJSON(w, http.StatusNotFound, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "partner not found"})
		return
	}
	u.SwornPartnerID = partner.UserID
	partner.SwornPartnerID = u.UserID
	_ = s.persistLocked()

	writeJSON(w, http.StatusOK, struct {
		OK            bool        `json:"ok"`
		PartnerUserID string      `json:"partner_user_id"`
		CombatBonus   int         `json:"combat_bonus"`
		Profile       UserProfile `json:"profile"`
	}{OK: true, PartnerUserID: partner.UserID, CombatBonus: 0, Profile: *u})
}

func (s *Service) handleRoomFirework(w http.ResponseWriter, r *http.Request) {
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
	if !exists {
		writeJSON(w, http.StatusNotFound, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "room not found"})
		return
	}
	isMember := false
	for _, m := range rm.Members {
		if m.UserID == u.UserID {
			isMember = true
			break
		}
	}
	if !isMember {
		writeJSON(w, http.StatusForbidden, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "only room members can cast celebration fireworks"})
		return
	}
	if rm.FireworkCount >= maxFireworksPerRoom {
		writeJSON(w, http.StatusTooManyRequests, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "room celebration firework limit reached"})
		return
	}
	if u.FireworkStock <= 0 {
		writeJSON(w, http.StatusPaymentRequired, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "no celebration fireworks in stock"})
		return
	}
	const perCastGift = 30
	const weeklyGiftCap = 300
	wk := isoWeekKey(time.Now())
	u.FireworkStock--
	rm.FireworkCount++
	giftedMembers := 0
	for _, m := range rm.Members {
		mu, ok := s.users[m.UserID]
		if !ok {
			continue
		}
		if mu.FireworkGiftWeekKey != wk {
			mu.FireworkGiftWeekKey = wk
			mu.FireworkGiftCoins = 0
		}
		rem := weeklyGiftCap - mu.FireworkGiftCoins
		if rem > 0 {
			add := min(perCastGift, rem)
			mu.FireworkGiftCoins += add
			mu.CosmeticCoins += add
			giftedMembers++
		}
	}
	_ = s.persistLocked()

	writeJSON(w, http.StatusOK, struct {
		OK            bool        `json:"ok"`
		RoomID        string      `json:"room_id"`
		FireworkCount int         `json:"firework_count"`
		GiftedMembers int         `json:"gifted_members"`
		WeeklyCap     int         `json:"weekly_cap"`
		Profile       UserProfile `json:"profile"`
	}{
		OK:            true,
		RoomID:        rm.RoomID,
		FireworkCount: rm.FireworkCount,
		GiftedMembers: giftedMembers,
		WeeklyCap:     weeklyGiftCap,
		Profile:       *u,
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
		TwoVsTwo          bool   `json:"two_vs_two"`
		FriendRoom        bool   `json:"friend_room"`
		ChallengeCode     string `json:"challenge_code"`
		Mode              string `json:"mode"`
		MapID             string `json:"map_id"`
		Affix             string `json:"affix"`
		SecondaryAffix    string `json:"secondary_affix"`
		ExpeditionChapter string `json:"expedition_chapter"`
		UseGoldenScroll   bool   `json:"use_golden_scroll"`
		PublicDuelTitle   string `json:"public_duel_title"`
		BotDifficulty     string `json:"bot_difficulty"`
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
	nowUnix := time.Now().Unix()
	var practice *Challenge
	if req.ChallengeCode != "" {
		c, ok := s.challengeLocked(req.ChallengeCode)
		if !ok || c.PuzzleID != "" {
			friendError(w, 404, "template unavailable")
			return
		}
		if req.TwoVsTwo || req.UseGoldenScroll || req.SecondaryAffix != "" || req.ExpeditionChapter != "" || req.PublicDuelTitle != "" {
			friendError(w, 400, "incompatible challenge options")
			return
		}
		req.Mode, req.MapID, req.BotDifficulty, req.Affix = "classic_pvp", "spring_town_01", c.Difficulty, c.Affix
		practice = &c
	}
	if req.Mode == "" {
		req.Mode = "classic_pvp"
	}
	if _, ok := s.modeByID[req.Mode]; !ok {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "invalid mode"})
		return
	}
	if req.MapID == "" {
		req.MapID = "spring_town_01"
	}
	if req.Affix == "" {
		req.Affix = "standard"
	}
	if _, ok := s.affixByID[req.Affix]; !ok {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "invalid affix"})
		return
	}
	secAffix := strings.TrimSpace(req.SecondaryAffix)
	if secAffix != "" {
		if u.PartyPassExpiresUnix <= nowUnix {
			writeJSON(w, http.StatusForbidden, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "active party host pass required for dual-affix custom rooms"})
			return
		}
		af, exists := s.affixByID[secAffix]
		if !exists || !af.Symmetric || secAffix == req.Affix {
			writeJSON(w, http.StatusBadRequest, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "invalid or duplicate secondary_affix"})
			return
		}
	}
	chapterID := strings.TrimSpace(req.ExpeditionChapter)
	if req.Mode == "coop_expedition" {
		if chapterID == "" {
			chapterID = "ch1_dragon_lantern"
		}
		ch, exists := s.chapterByID[chapterID]
		if !exists {
			writeJSON(w, http.StatusNotFound, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "expedition chapter not found"})
			return
		}
		if !ch.FreeAccess && !hasString(u.OwnedItems, ch.RequiredDLCItemID) {
			writeJSON(w, http.StatusForbidden, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "host requires expedition DLC (friends join free once host owns it)"})
			return
		}
	}
	duelTitle := strings.TrimSpace(req.PublicDuelTitle)
	if runes := []rune(duelTitle); len(runes) > 24 {
		duelTitle = string(runes[:24])
	}
	if req.UseGoldenScroll && u.GoldenScrollStock <= 0 {
		writeJSON(w, http.StatusPaymentRequired, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "no golden duel scroll in stock"})
		return
	}

	if req.TwoVsTwo && (!req.FriendRoom || req.Mode != "classic_pvp") {
		friendError(w, 400, "2v2 requires a classic friend room")
		return
	}
	botDiff := normalizeBotDifficulty(req.BotDifficulty)
	roomID := "lhroom_" + randHex(4)
	if practice != nil {
		roomID = "lhpractice_" + randHex(12)
	}
	rm := &LobbyRoom{
		Practice:          practice,
		TwoVsTwo:          req.TwoVsTwo,
		RoomID:            roomID,
		HostUserID:        u.UserID,
		Mode:              req.Mode,
		MapID:             req.MapID,
		Affix:             req.Affix,
		SecondaryAffix:    secAffix,
		ExpeditionChapter: chapterID,
		Status:            "waiting",
		GoldenDuelPending: req.UseGoldenScroll,
		PublicDuelTitle:   duelTitle,
		BotDifficulty:     botDiff,
		Members:           []RoomMember{s.buildRoomMemberLocked(u, 1, nowUnix)},
	}
	s.recomputeRoomSharedPerksLocked(rm)
	if req.FriendRoom {
		if !(rm.Mode == "classic_pvp" && (rm.MapID == "spring_town_01" || rm.MapID == "pig" || rm.MapID == "desert") || rm.Mode == "coop_expedition" && rm.MapID == "exploration") {
			friendError(w, 400, "invalid friend map")
			return
		}
		// A rematch never consumes a second scroll or extends a time-limited room perk.
		if practice == nil && rm.Mode == "classic_pvp" && !rm.GoldenDuelPending && rm.SecondaryAffix == "" {
			rm.Round = 1
		}
		if !s.assignInviteLocked(rm, nowUnix) {
			friendError(w, 503, "no code available")
			return
		}
	}
	s.rooms[roomID] = rm

	writeJSON(w, http.StatusOK, struct {
		OK   bool      `json:"ok"`
		Room LobbyRoom `json:"room"`
	}{OK: true, Room: *rm})
}

func normalizeBotDifficulty(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "casual", "normal", "master":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "normal"
	}
}

func bubbleSkinNum(itemID string) string {
	return strings.TrimPrefix(itemID, "bubble_")
}

func (s *Service) handleRoomList(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := make([]LobbyRoom, 0, len(s.rooms))
	for _, rm := range s.rooms {
		if rm.Status == "waiting" && !rm.private() && rm.Practice == nil {
			list = append(list, *rm)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		gi := list[i].GoldenDuelPending || list[i].GoldenDuelActive
		gj := list[j].GoldenDuelPending || list[j].GoldenDuelActive
		if gi != gj {
			return gi
		}
		return list[i].RoomID < list[j].RoomID
	})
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
		RoomCode string `json:"room_code"`
		RoomID   string `json:"room_id"`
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
	rm := s.rooms[req.RoomID]
	if req.RoomCode != "" {
		rm = s.invites[req.RoomCode]
	}
	if rm == nil || rm.Round > 1 || (rm.Practice != nil && rm.RoomCode == "") || rm.RoomCode != req.RoomCode || (req.RoomID != "" && rm.RoomID != req.RoomID) || !rm.joinable() {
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
	if len(rm.Members) >= 4 || (rm.Practice != nil && len(rm.Members) >= 2) {
		writeJSON(w, http.StatusConflict, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "room full"})
		return
	}
	team := (len(rm.Members) % 2) + 1
	if rm.Mode == "coop_expedition" || rm.Practice != nil {
		team = 1
	}
	rm.Members = append(rm.Members, s.buildRoomMemberLocked(u, team, time.Now().Unix()))
	if rm.RoomCode != "" {
		rm.Members[len(rm.Members)-1].Ready = false
		rm.resetSquadReady()
	}
	s.recomputeRoomSharedPerksLocked(rm)

	writeJSON(w, http.StatusOK, struct {
		OK   bool      `json:"ok"`
		Room LobbyRoom `json:"room"`
	}{OK: true, Room: *rm})
}

func (s *Service) handleRoomReady(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		friendError(w, 405, "post required")
		return
	}
	var req struct {
		RoomID       string `json:"room_id"`
		Ready        bool   `json:"ready"`
		TeamRevision int    `json:"team_revision"`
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
	if !rm.hasMember(u.UserID) {
		friendError(w, 403, "member required")
		return
	}
	if rm.Round > 1 && !rm.rematchJoined[u.UserID] {
		friendError(w, 409, "join the rematch first")
		return
	}
	if rm.TwoVsTwo && (len(rm.Members) != 4 || req.TeamRevision != rm.TeamRevision) {
		friendError(w, 409, "check the new teams first")
		return
	}
	if !rm.joinable() || (rm.private() && rm.HostUserID == u.UserID && !req.Ready) {
		friendError(w, 409, "cannot change ready state")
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
	if r.Method != http.MethodPost {
		friendError(w, 405, "post required")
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
	if !exists {
		writeJSON(w, http.StatusOK, struct {
			OK bool `json:"ok"`
		}{OK: true})
		return
	}
	if !rm.hasMember(u.UserID) {
		friendError(w, 403, "member required")
		return
	}
	if rm.Status == "starting" || rm.Status == "in_battle" {
		friendError(w, 409, "room already started")
		return
	}
	// A completed roster is immutable. Leaving a rematch cancels it for everyone.
	if rm.Status == "finished" && rm.Round > 0 {
		s.declineRematchLocked(rm)
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if rm.Round > 1 {
		delete(s.rooms, rm.RoomID)
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	kept := rm.Members[:0]
	for _, m := range rm.Members {
		if m.UserID != u.UserID {
			kept = append(kept, m)
		}
	}
	rm.Members = kept
	if len(rm.Members) == 0 || (rm.RoomCode != "" && rm.HostUserID == u.UserID) {
		s.removeInviteLocked(rm)
		delete(s.rooms, req.RoomID)
	} else {
		if rm.Mode != "coop_expedition" && rm.Practice == nil {
			for i := range rm.Members {
				rm.Members[i].TeamID = 1 + i%2
			}
		}
		rm.resetSquadReady()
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
	nowUnix := time.Now().Unix()
	// Snapshot the trial before dispatch. Do not consume it on a failed start.
	if rm.Status != "waiting" {
		s.mu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "message": "room is no longer waiting"})
		return
	}
	if rm.private() {
		if rm.TwoVsTwo && !rm.validTeams() {
			s.mu.Unlock()
			friendError(w, 409, "need two teams of two")
			return
		}
		if !rm.joinable() || len(rm.Members) < 2 {
			s.mu.Unlock()
			friendError(w, 409, "need a live invitation and two players")
			return
		}
		for _, m := range rm.Members {
			if !m.Ready {
				s.mu.Unlock()
				friendError(w, 409, "not ready")
				return
			}
		}
	}
	trials, reserved := s.reserveTrialsLocked(rm.Members)
	if !reserved {
		s.mu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "message": "a trial is already starting"})
		return
	}
	rm.Status = "starting"
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if rm.Status == "starting" {
			rm.Status = "waiting"
		}
		s.releaseTrialsLocked(trials)
	}()
	for i := range rm.Members {
		if mu, exists := s.users[rm.Members[i].UserID]; exists {
			rm.Members[i] = s.buildRoomMemberLocked(mu, rm.Members[i].TeamID, nowUnix)
		}
	}
	s.recomputeRoomSharedPerksLocked(rm)

	goldenActive := false
	if rm.GoldenDuelPending && u.GoldenScrollStock > 0 {
		goldenActive = true
	}

	players := make([]battleCreatePlayer, 0, len(rm.Members))
	for _, m := range rm.Members {
		players = append(players, battleCreatePlayer{
			UserID:         m.UserID,
			Nickname:       m.Nickname,
			HeroID:         m.HeroID,
			BubbleSkinID:   m.BubbleSkinID,
			OutfitID:       m.OutfitID,
			CompanionID:    m.CompanionID,
			CompanionStage: m.CompanionStage,
			MountSkinID:    m.MountSkinID,
			DyeID:          m.DyeID,
			SwornPartnerID: m.SwornPartnerID,
			TeamID:         m.TeamID,
		})
	}
	// Spawn order is A1, B1, A2, B2. Keep lobby seats stable for the UI.
	if rm.TwoVsTwo {
		for i := 1; i < len(players); i++ {
			if players[i].TeamID == 1 {
				players[2], players[i] = players[i], players[2]
				break
			}
		}
	}
	createPayload := battleCreateReq{
		Practice:          rm.Practice,
		RoomID:            rm.RoomID,
		Mode:              rm.Mode,
		MapID:             rm.MapID,
		Affix:             rm.Affix,
		SecondaryAffix:    rm.SecondaryAffix,
		ExpeditionChapter: rm.ExpeditionChapter,
		TeamResonanceSkin: rm.TeamResonanceSkin,
		GoldenDuelActive:  goldenActive,
		PublicDuelTitle:   rm.PublicDuelTitle,
		BotDifficulty:     rm.BotDifficulty,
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
	if rm.Status == "starting" {
		rm.Status = "in_battle"
		s.removeInviteLocked(rm)
	}
	s.consumeTrialsLocked(trials)
	// Deduct Golden Duel Scroll ONLY after battle room creation succeeds (zero loss if room aborts).
	if goldenActive && u.GoldenScrollStock > 0 {
		u.GoldenScrollStock--
		rm.GoldenDuelActive = true
		rm.GoldenDuelPending = false
	}
	_ = s.persistLocked()
	s.mu.Unlock()

	exp := time.Now().Add(20 * time.Minute).Unix()
	tickets := make([]MemberTicket, 0, 1)
	myTicket := ""
	for _, m := range membersSnap {
		// Guests exchange their own authenticated session for a ticket via rooms/reconnect.
		if m.UserID != u.UserID {
			continue
		}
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
		myTicket = tk
	}

	writeJSON(w, http.StatusOK, struct {
		OK                bool           `json:"ok"`
		RoomID            string         `json:"room_id"`
		BattleWSURL       string         `json:"battle_ws_url"`
		Ticket            string         `json:"ticket"`
		MemberTickets     []MemberTicket `json:"member_tickets"`
		TeamResonanceSkin string         `json:"team_resonance_skin"`
		HostSharedDLC     bool           `json:"host_shared_dlc"`
		SecondaryAffix    string         `json:"secondary_affix"`
		ExpeditionChapter string         `json:"expedition_chapter"`
		GoldenDuelActive  bool           `json:"golden_duel_active"`
		BotDifficulty     string         `json:"bot_difficulty"`
	}{
		OK:                true,
		RoomID:            rm.RoomID,
		BattleWSURL:       strings.TrimRight(s.cfg.BattlePublicWSURL, "/") + "/ws",
		Ticket:            myTicket,
		MemberTickets:     tickets,
		TeamResonanceSkin: rm.TeamResonanceSkin,
		HostSharedDLC:     rm.HostSharedDLC,
		SecondaryAffix:    rm.SecondaryAffix,
		ExpeditionChapter: rm.ExpeditionChapter,
		GoldenDuelActive:  rm.GoldenDuelActive,
		BotDifficulty:     rm.BotDifficulty,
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
		rm.recordRound(payload.WinnerTeam, time.Now().Unix())
	}
	if payload.Mode == "workshop_puzzle" {
		// Publish only a signed clear of the current author revision. Persist
		// settlement idempotency and publication together, or allow retry.
		p := s.puzzles[payload.PuzzleID]
		var before WorkshopPuzzle
		if p != nil {
			before = *p
		}
		s.applyPuzzleSettlementLocked(payload)
		if s.persistLocked() != nil {
			delete(s.settledRooms, payload.RoomID)
			if p != nil {
				*p = before
			}
			friendError(w, 503, "settlement not saved")
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true, "idempotent": false})
		return
	}
	now := time.Now()
	for _, ps := range payload.Players {
		u, ok := s.users[ps.UserID]
		if !ok {
			continue
		}
		// Practice matches also grant no progression.
		if strings.HasPrefix(payload.RoomID, "lhpractice_") {
			continue
		}
		u.MatchesPlayed++
		if ps.Won {
			u.MatchesWon++
		}
		u.TotalKills += ps.Kills
		u.TotalRescues += ps.Rescues
		s.creditPassXPLocked(u, ps.PassXP)
		seasonPts := 1
		if ps.Won {
			seasonPts = 2
		}
		s.creditSeasonPointsLocked(u, seasonPts, now)
		compID := ps.CompanionID
		if compID == "" {
			compID = u.EquippedCompanion
		}
		s.creditCompanionMatchLocked(u, compID)
		u.CosmeticCoins += ps.CoinsEarned
	}
	_ = s.persistLocked()

	writeJSON(w, http.StatusOK, struct {
		OK         bool `json:"ok"`
		Idempotent bool `json:"idempotent"`
	}{OK: true, Idempotent: false})
}
