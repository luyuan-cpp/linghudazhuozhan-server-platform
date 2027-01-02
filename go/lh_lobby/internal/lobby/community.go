package lobby

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/luyuan-cpp/linghudazhuozhan-server-platform/go/lh_lobby/internal/fairplay"
)

type GridCoord struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type CupMatch struct {
	MatchID   string `json:"match_id"`
	RoundName string `json:"round_name"`
	TeamA     string `json:"team_a"`
	TeamB     string `json:"team_b"`
	Status    string `json:"status"` // waiting, finished
	Winner    string `json:"winner"`
}

type CupPrediction struct {
	MatchID    string `json:"match_id"`
	UserID     string `json:"user_id"`
	PickedTeam string `json:"picked_team"`
	Hit        bool   `json:"hit"`
}

type ChampionShowcaseEntry struct {
	UserID     string `json:"user_id"`
	Nickname   string `json:"nickname"`
	HeroID     string `json:"hero_id"`
	OutfitCode string `json:"outfit_code"`
	MatchesWon int    `json:"matches_won"`
	Tagline    string `json:"tagline"`
}

type WorkshopPuzzle struct {
	PuzzleID     string      `json:"puzzle_id"`
	AuthorUserID string      `json:"author_user_id"`
	AuthorName   string      `json:"author_name"`
	Title        string      `json:"title"`
	Hint         string      `json:"hint"`
	TileTheme    string      `json:"tile_theme"` // "", "workshop_tile_wealth_temple"
	Status       string      `json:"status"`     // draft, published
	SpecRevision int         `json:"spec_revision"`
	BubbleLimit  int         `json:"bubble_limit"`
	Crates       []GridCoord `json:"crates"`
	Walls        []GridCoord `json:"walls"`
	Plays        int         `json:"plays"`
	Clears       int         `json:"clears"`
	Likes        int         `json:"likes"`
	ClearedBy    []string    `json:"cleared_by"`
	LikedBy      []string    `json:"liked_by"`
}

type ActiveSeasonInfo struct {
	SeasonTerm   int    `json:"season_term"`
	CycleIndex   int    `json:"cycle_index"`
	SeasonID     string `json:"season_id"`
	Name         string `json:"name"`
	ThemeAffix   string `json:"theme_affix"`
	BadgeID      string `json:"badge_id"`
	BadgeName    string `json:"badge_name"`
	MaxPoints    int    `json:"max_points"`
	EndsAtUnix   int64  `json:"ends_at_unix"`
	NeverExpires bool   `json:"never_expires"`
}

func defaultCupMatches() []CupMatch {
	return []CupMatch{
		{MatchID: "cup_semi_1", RoundName: "半决赛·青龙组", TeamA: "赤兔青龙队", TeamB: "花果齐天队", Status: "waiting"},
		{MatchID: "cup_semi_2", RoundName: "半决赛·白虎组", TeamA: "豹头梁山队", TeamB: "常山银枪队", Status: "waiting"},
		{MatchID: "cup_final_1", RoundName: "周末道场总决赛", TeamA: "青龙组胜者", TeamB: "白虎组胜者", Status: "waiting"},
	}
}

func defaultChampionShowcase() []ChampionShowcaseEntry {
	return []ChampionShowcaseEntry{
		{
			UserID:     "npc_champ_guanyu",
			Nickname:   "武圣关云长",
			HeroID:     "guan_yu",
			OutfitCode: "LH1:guan_yu|bubble_1445|outfit_guan_yu_vermilion|companion_jade_panda|mount_golden_pumpkin_cart|dye_vermilion_gold|resonance_spring_wealth_hall",
			MatchesWon: 18,
			Tagline:    "朱绢暖金配金龙糖泡，一键试穿或85折抄作业",
		},
		{
			UserID:     "npc_champ_wukong",
			Nickname:   "齐天孙悟空",
			HeroID:     "sun_wukong",
			OutfitCode: "LH1:sun_wukong|bubble_1189|outfit_sun_wukong_vermilion|companion_cloud_alpaca|mount_jade_spring_basin|dye_celadon_frost|resonance_spring_wealth_hall",
			MatchesWon: 15,
			Tagline:    "云绒羊驼加涌泉玉盆，零数值纯整活穿搭",
		},
	}
}

func defaultWorkshopPuzzles() []WorkshopPuzzle {
	return []WorkshopPuzzle{
		{
			PuzzleID:     "puz_official_1",
			AuthorUserID: "system_linghu",
			AuthorName:   "灵葫残局师",
			Title:        "一泡双箱入门残局",
			Hint:         "在十字路口放泡一次炸开双木箱，击破演武傀儡",
			TileTheme:    "",
			Status:       "published",
			SpecRevision: 1,
			BubbleLimit:  4,
			Crates:       []GridCoord{{X: 3, Y: 1}, {X: 1, Y: 3}, {X: 3, Y: 3}, {X: 5, Y: 3}},
			Walls:        []GridCoord{{X: 4, Y: 2}, {X: 2, Y: 4}},
			Plays:        12,
			Clears:       9,
			Likes:        7,
			ClearedBy:    []string{},
			LikedBy:      []string{},
		},
		{
			PuzzleID:     "puz_official_2",
			AuthorUserID: "system_linghu",
			AuthorName:   "招财机关匠",
			Title:        "招财庙会连爆阵",
			Hint:         "利用连环水泡穿透中轴木箱封位",
			TileTheme:    "workshop_tile_wealth_temple",
			Status:       "published",
			SpecRevision: 1,
			BubbleLimit:  5,
			Crates:       []GridCoord{{X: 5, Y: 5}, {X: 7, Y: 5}, {X: 9, Y: 5}, {X: 7, Y: 7}},
			Walls:        []GridCoord{{X: 6, Y: 4}, {X: 8, Y: 4}, {X: 6, Y: 8}, {X: 8, Y: 8}},
			Plays:        8,
			Clears:       5,
			Likes:        5,
			ClearedBy:    []string{},
			LikedBy:      []string{},
		},
	}
}

// resolveActiveSeason computes the deterministic infinite auto-cycling season from a fixed UTC anchor.
func (s *Service) resolveActiveSeason(now time.Time) ActiveSeasonInfo {
	seasons := s.catalog.Seasons
	if len(seasons) == 0 {
		return ActiveSeasonInfo{SeasonTerm: 1, CycleIndex: 1, SeasonID: "s1_spring_wealth", MaxPoints: 12, NeverExpires: true}
	}
	const periodSec int64 = 28 * 86400
	anchor := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Unix()
	elapsed := now.Unix() - anchor
	if elapsed < 0 {
		elapsed = 0
	}
	idx := int(elapsed / periodSec)
	sd := seasons[idx%len(seasons)]
	return ActiveSeasonInfo{
		SeasonTerm:   idx + 1,
		CycleIndex:   (idx / len(seasons)) + 1,
		SeasonID:     sd.SeasonID,
		Name:         sd.Name,
		ThemeAffix:   sd.ThemeAffix,
		BadgeID:      sd.BadgeID,
		BadgeName:    sd.BadgeName,
		MaxPoints:    sd.MaxPoints,
		EndsAtUnix:   anchor + int64(idx+1)*periodSec,
		NeverExpires: true,
	}
}

func (s *Service) findSeasonDef(seasonID string) (fairplay.SeasonDef, bool) {
	for _, sd := range s.catalog.Seasons {
		if sd.SeasonID == seasonID {
			return sd, true
		}
	}
	return fairplay.SeasonDef{}, false
}

// creditSeasonPointsLocked credits current season points; once capped (12), overflow auto-unlocks past badges.
func (s *Service) creditSeasonPointsLocked(u *UserProfile, pts int, now time.Time) {
	if pts <= 0 || len(s.catalog.Seasons) == 0 {
		return
	}
	active := s.resolveActiveSeason(now)
	if u.SeasonTerm != active.SeasonTerm {
		u.SeasonTerm = active.SeasonTerm
		u.SeasonPoints = 0
	}
	if u.UnlockedBadges == nil {
		u.UnlockedBadges = []string{}
	}
	overflow := 0
	if u.SeasonPoints < active.MaxPoints {
		need := active.MaxPoints - u.SeasonPoints
		use := min(pts, need)
		u.SeasonPoints += use
		overflow = pts - use
		if u.SeasonPoints >= active.MaxPoints && !hasString(u.UnlockedBadges, active.BadgeID) {
			u.UnlockedBadges = append(u.UnlockedBadges, active.BadgeID)
			sort.Strings(u.UnlockedBadges)
		}
	} else {
		overflow = pts
	}
	if overflow <= 0 {
		return
	}
	// Pick retro target season (user chosen or first unowned badge).
	var target fairplay.SeasonDef
	hasTarget := false
	if u.RetroTargetSeasonID != "" {
		if sd, ok := s.findSeasonDef(u.RetroTargetSeasonID); ok && !hasString(u.UnlockedBadges, sd.BadgeID) {
			target = sd
			hasTarget = true
		}
	}
	if !hasTarget {
		for _, sd := range s.catalog.Seasons {
			if sd.SeasonID != active.SeasonID && !hasString(u.UnlockedBadges, sd.BadgeID) {
				target = sd
				u.RetroTargetSeasonID = sd.SeasonID
				hasTarget = true
				break
			}
		}
	}
	if !hasTarget {
		return
	}
	u.RetroPoints += overflow
	if u.RetroPoints >= target.MaxPoints {
		u.RetroPoints = 0
		if !hasString(u.UnlockedBadges, target.BadgeID) {
			u.UnlockedBadges = append(u.UnlockedBadges, target.BadgeID)
			sort.Strings(u.UnlockedBadges)
		}
		u.RetroTargetSeasonID = ""
	}
}

func (s *Service) handleSeasonState(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	active := s.resolveActiveSeason(time.Now())
	var prof *UserProfile
	if u, ok := s.authUserLocked(r); ok {
		if u.SeasonTerm != active.SeasonTerm {
			u.SeasonTerm = active.SeasonTerm
			u.SeasonPoints = 0
		}
		prof = u
	}
	resp := struct {
		OK             bool                 `json:"ok"`
		ActiveSeason   ActiveSeasonInfo     `json:"active_season"`
		Seasons        []fairplay.SeasonDef `json:"seasons"`
		SeasonPoints   int                  `json:"season_points"`
		RetroTargetID  string               `json:"retro_target_season_id"`
		RetroPoints    int                  `json:"retro_points"`
		UnlockedBadges []string             `json:"unlocked_badges"`
	}{
		OK:             true,
		ActiveSeason:   active,
		Seasons:        s.catalog.Seasons,
		UnlockedBadges: []string{},
	}
	if prof != nil {
		resp.SeasonPoints = prof.SeasonPoints
		resp.RetroTargetID = prof.RetroTargetSeasonID
		resp.RetroPoints = prof.RetroPoints
		resp.UnlockedBadges = append([]string(nil), prof.UnlockedBadges...)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Service) handleSeasonRetroTarget(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	var req struct {
		SeasonID string `json:"season_id"`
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
	sd, exists := s.findSeasonDef(req.SeasonID)
	if !exists {
		writeJSON(w, http.StatusNotFound, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "season not found"})
		return
	}
	if hasString(u.UnlockedBadges, sd.BadgeID) {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "season badge already permanently unlocked"})
		return
	}
	u.RetroTargetSeasonID = sd.SeasonID
	_ = s.persistLocked()
	writeJSON(w, http.StatusOK, struct {
		OK                  bool        `json:"ok"`
		RetroTargetSeasonID string      `json:"retro_target_season_id"`
		BadgeName           string      `json:"badge_name"`
		Profile             UserProfile `json:"profile"`
	}{OK: true, RetroTargetSeasonID: sd.SeasonID, BadgeName: sd.BadgeName, Profile: *u})
}

func (s *Service) handleCupState(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var myPreds []CupPrediction
	if u, ok := s.authUserLocked(r); ok {
		for _, p := range s.cupPredictions {
			if p.UserID == u.UserID {
				myPreds = append(myPreds, p)
			}
		}
	}
	if myPreds == nil {
		myPreds = []CupPrediction{}
	}
	writeJSON(w, http.StatusOK, struct {
		OK            bool                    `json:"ok"`
		ZeroGambling  bool                    `json:"zero_gambling"`
		Matches       []CupMatch              `json:"matches"`
		MyPredictions []CupPrediction         `json:"my_predictions"`
		Champions     []ChampionShowcaseEntry `json:"champions"`
	}{
		OK:            true,
		ZeroGambling:  true,
		Matches:       s.cupMatches,
		MyPredictions: myPreds,
		Champions:     s.championShowcase,
	})
}

func (s *Service) handleCupPredict(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	var req struct {
		MatchID    string `json:"match_id"`
		PickedTeam string `json:"picked_team"`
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
	var target *CupMatch
	for i := range s.cupMatches {
		if s.cupMatches[i].MatchID == req.MatchID {
			target = &s.cupMatches[i]
			break
		}
	}
	if target == nil || target.Status != "waiting" {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "cup match not open for free prediction"})
		return
	}
	if req.PickedTeam != target.TeamA && req.PickedTeam != target.TeamB {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "picked_team must match TeamA or TeamB"})
		return
	}
	updated := false
	for i := range s.cupPredictions {
		if s.cupPredictions[i].MatchID == target.MatchID && s.cupPredictions[i].UserID == u.UserID {
			s.cupPredictions[i].PickedTeam = req.PickedTeam
			updated = true
			break
		}
	}
	if !updated {
		s.cupPredictions = append(s.cupPredictions, CupPrediction{
			MatchID:    target.MatchID,
			UserID:     u.UserID,
			PickedTeam: req.PickedTeam,
		})
	}
	_ = s.persistLocked()
	writeJSON(w, http.StatusOK, struct {
		OK         bool   `json:"ok"`
		MatchID    string `json:"match_id"`
		PickedTeam string `json:"picked_team"`
		StakeCost  int    `json:"stake_cost"`
		Gambling   bool   `json:"gambling"`
	}{OK: true, MatchID: target.MatchID, PickedTeam: req.PickedTeam, StakeCost: 0, Gambling: false})
}

func (s *Service) handleCupShowcaseRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	var req struct {
		Tagline string `json:"tagline"`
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
	code := fmt.Sprintf("LH1:%s|%s|%s|%s|%s|%s|%s",
		u.SelectedHeroID, u.EquippedBubble, u.EquippedOutfit, u.EquippedCompanion, u.EquippedMountSkin, u.EquippedDye, u.EquippedResonance)
	tagline := strings.TrimSpace(req.Tagline)
	if tagline == "" {
		tagline = "纯技术零数值穿搭展示，欢迎试穿或85折抄作业"
	}
	if runes := []rune(tagline); len(runes) > 36 {
		tagline = string(runes[:36])
	}
	entry := ChampionShowcaseEntry{
		UserID:     u.UserID,
		Nickname:   u.Nickname,
		HeroID:     u.SelectedHeroID,
		OutfitCode: code,
		MatchesWon: u.MatchesWon,
		Tagline:    tagline,
	}
	replaced := false
	for i := range s.championShowcase {
		if s.championShowcase[i].UserID == u.UserID {
			s.championShowcase[i] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		s.championShowcase = append([]ChampionShowcaseEntry{entry}, s.championShowcase...)
		if len(s.championShowcase) > 8 {
			s.championShowcase = s.championShowcase[:8]
		}
	}
	_ = s.persistLocked()
	writeJSON(w, http.StatusOK, struct {
		OK        bool                    `json:"ok"`
		Entry     ChampionShowcaseEntry   `json:"entry"`
		Champions []ChampionShowcaseEntry `json:"champions"`
	}{OK: true, Entry: entry, Champions: s.championShowcase})
}

func (s *Service) handleWorkshopList(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	callerID := ""
	if u, ok := s.authUserLocked(r); ok {
		callerID = u.UserID
	}
	out := make([]WorkshopPuzzle, 0, len(s.puzzles))
	for _, p := range s.puzzles {
		if p.Status == "published" || (callerID != "" && p.AuthorUserID == callerID) {
			out = append(out, *p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Likes != out[j].Likes {
			return out[i].Likes > out[j].Likes
		}
		return out[i].PuzzleID < out[j].PuzzleID
	})
	writeJSON(w, http.StatusOK, struct {
		OK      bool             `json:"ok"`
		Puzzles []WorkshopPuzzle `json:"puzzles"`
	}{OK: true, Puzzles: out})
}

func (s *Service) handleWorkshopSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	var req struct {
		PuzzleID    string      `json:"puzzle_id"`
		Revision    *int        `json:"spec_revision"`
		Title       string      `json:"title"`
		Hint        string      `json:"hint"`
		TileTheme   string      `json:"tile_theme"`
		BubbleLimit int         `json:"bubble_limit"`
		Crates      []GridCoord `json:"crates"`
		Walls       []GridCoord `json:"walls"`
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
	title := strings.TrimSpace(req.Title)
	if runes := []rune(title); len(runes) < 2 || len(runes) > 20 {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "puzzle title must be 2..20 chars"})
		return
	}
	if req.TileTheme != "" && !hasString(u.OwnedItems, req.TileTheme) {
		writeJSON(w, http.StatusForbidden, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "tile theme cosmetic not owned"})
		return
	}
	if len(req.Crates) == 0 || len(req.Crates) > 40 || len(req.Walls) > 40 {
		writeJSON(w, http.StatusBadRequest, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "invalid crate/wall count"})
		return
	}
	used := map[GridCoord]bool{{X: 1, Y: 1}: true}
	for _, c := range append(append([]GridCoord(nil), req.Crates...), req.Walls...) {
		if used[c] {
			friendError(w, 400, "overlap or reserved spawn")
			return
		}
		used[c] = true
		if c.X < 1 || c.X >= 14 || c.Y < 1 || c.Y >= 12 {
			writeJSON(w, http.StatusBadRequest, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "grid coordinates out of 15x13 inner bounds"})
			return
		}
	}
	limit := req.BubbleLimit
	if limit < 0 || limit > 20 || (req.Revision != nil && limit == 0) {
		friendError(w, 400, "invalid bubble limit")
		return
	}
	if limit == 0 {
		limit = 6
	}

	var p, previous *WorkshopPuzzle
	if req.PuzzleID != "" {
		existing, exists := s.puzzles[req.PuzzleID]
		if !exists || existing.AuthorUserID != u.UserID {
			writeJSON(w, http.StatusForbidden, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "puzzle not found or not author"})
			return
		}
		if req.Revision != nil && *req.Revision != existing.SpecRevision {
			friendError(w, 409, "puzzle changed")
			return
		}
		previous = existing
		next := *existing
		p = &next
		p.Plays, p.Clears, p.Likes = 0, 0, 0
		p.ClearedBy, p.LikedBy = []string{}, []string{}
		p.SpecRevision++
		// Self-verification invariant: any edit resets published puzzle back to draft!
		p.Status = "draft"
	} else {
		authored := 0
		for _, ex := range s.puzzles {
			if ex.AuthorUserID == u.UserID {
				authored++
			}
		}
		if authored >= 10 {
			writeJSON(w, http.StatusBadRequest, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "max 10 authored puzzles per player"})
			return
		}
		pid := "puz_" + randHex(4)
		p = &WorkshopPuzzle{
			PuzzleID:     pid,
			AuthorUserID: u.UserID,
			AuthorName:   u.Nickname,
			Status:       "draft",
			SpecRevision: 1,
			ClearedBy:    []string{},
			LikedBy:      []string{},
		}
	}
	p.Title = title
	p.Hint = strings.TrimSpace(req.Hint)
	p.TileTheme = req.TileTheme
	p.BubbleLimit = limit
	p.Crates = append([]GridCoord(nil), req.Crates...)
	p.Walls = append([]GridCoord{}, req.Walls...)
	s.puzzles[p.PuzzleID] = p
	if s.persistLocked() != nil {
		if previous != nil {
			s.puzzles[p.PuzzleID] = previous
		} else {
			delete(s.puzzles, p.PuzzleID)
		}
		friendError(w, 503, "draft not saved")
		return
	}

	writeJSON(w, http.StatusOK, struct {
		OK     bool           `json:"ok"`
		Puzzle WorkshopPuzzle `json:"puzzle"`
	}{OK: true, Puzzle: *p})
}

func (s *Service) handleWorkshopPlay(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	var req struct {
		PuzzleID       string `json:"puzzle_id"`
		ChallengeCode  string `json:"challenge_code"`
		Revision       *int   `json:"spec_revision"`
		IsAuthorVerify bool   `json:"is_author_verify"`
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
	if req.ChallengeCode != "" {
		c, valid := s.challengeLocked(req.ChallengeCode)
		if !valid || c.PuzzleID == "" || req.IsAuthorVerify {
			s.mu.Unlock()
			friendError(w, 404, "challenge unavailable")
			return
		}
		req.PuzzleID = c.PuzzleID
	}
	p, exists := s.puzzles[req.PuzzleID]
	if !exists {
		s.mu.Unlock()
		writeJSON(w, http.StatusNotFound, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "puzzle not found"})
		return
	}
	if req.Revision != nil && *req.Revision != p.SpecRevision {
		s.mu.Unlock()
		friendError(w, 409, "puzzle changed")
		return
	}
	if req.IsAuthorVerify {
		if p.AuthorUserID != u.UserID {
			s.mu.Unlock()
			writeJSON(w, http.StatusForbidden, struct {
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}{OK: false, Message: "only author can self-verify draft puzzle"})
			return
		}
	} else if p.Status != "published" {
		s.mu.Unlock()
		writeJSON(w, http.StatusForbidden, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "puzzle must pass author self-verification before others can play"})
		return
	}
	member := s.buildRoomMemberLocked(u, 1, time.Now().Unix())
	trials, reserved := s.reserveTrialsLocked([]RoomMember{member})
	if !reserved {
		s.mu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "message": "a trial is already starting"})
		return
	}
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.releaseTrialsLocked(trials)
	}()
	roomID := "lhpuz_" + randHex(4)
	createPayload := battleCreateReq{
		RoomID:            roomID,
		Mode:              "workshop_puzzle",
		MapID:             "workshop_" + p.PuzzleID,
		Affix:             "standard",
		TeamResonanceSkin: member.ResonanceID,
		PuzzleID:          p.PuzzleID,
		PuzzleSpecRev:     p.SpecRevision,
		IsAuthorVerify:    req.IsAuthorVerify,
		WorkshopTileTheme: p.TileTheme,
		BubbleLimit:       p.BubbleLimit,
		CustomCrates:      append([]GridCoord(nil), p.Crates...),
		CustomWalls:       append([]GridCoord(nil), p.Walls...),
		SettlementURL:     strings.TrimRight(s.cfg.PublicSelfURL, "/") + "/internal/settlement",
		Players: []battleCreatePlayer{{
			UserID:         member.UserID,
			Nickname:       member.Nickname,
			HeroID:         member.HeroID,
			BubbleSkinID:   member.BubbleSkinID,
			OutfitID:       member.OutfitID,
			CompanionID:    member.CompanionID,
			CompanionStage: member.CompanionStage,
			MountSkinID:    member.MountSkinID,
			DyeID:          member.DyeID,
			TeamID:         1,
		}},
	}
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
		}{OK: false, Message: fmt.Sprintf("puzzle room create failed (%d): %s", resp.StatusCode, string(msg))})
		return
	}

	s.mu.Lock()
	if s.puzzles[p.PuzzleID] != p {
		s.mu.Unlock()
		friendError(w, 409, "puzzle changed while starting")
		return
	}
	s.consumeTrialsLocked(trials)
	p.Plays++
	_ = s.persistLocked()
	s.mu.Unlock()
	tk, _ := signTicket(s.cfg.SharedSecret, ticketClaims{
		RoomID:       roomID,
		UserID:       member.UserID,
		Nickname:     member.Nickname,
		HeroID:       member.HeroID,
		BubbleSkinID: member.BubbleSkinID,
		OutfitID:     member.OutfitID,
		TeamID:       1,
		ExpUnix:      time.Now().Add(20 * time.Minute).Unix(),
	})
	writeJSON(w, http.StatusOK, struct {
		OK             bool   `json:"ok"`
		RoomID         string `json:"room_id"`
		PuzzleID       string `json:"puzzle_id"`
		IsAuthorVerify bool   `json:"is_author_verify"`
		BattleWSURL    string `json:"battle_ws_url"`
		Ticket         string `json:"ticket"`
	}{
		OK:             true,
		RoomID:         roomID,
		PuzzleID:       p.PuzzleID,
		IsAuthorVerify: req.IsAuthorVerify,
		BattleWSURL:    strings.TrimRight(s.cfg.BattlePublicWSURL, "/") + "/ws",
		Ticket:         tk,
	})
}

func (s *Service) handleWorkshopLike(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "method not allowed"})
		return
	}
	var req struct {
		PuzzleID string `json:"puzzle_id"`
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
	p, exists := s.puzzles[req.PuzzleID]
	if !exists || p.Status != "published" {
		writeJSON(w, http.StatusNotFound, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "published puzzle not found"})
		return
	}
	if p.AuthorUserID == u.UserID {
		writeJSON(w, http.StatusForbidden, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "cannot like own puzzle"})
		return
	}
	if !hasString(p.ClearedBy, u.UserID) {
		writeJSON(w, http.StatusForbidden, struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}{OK: false, Message: "must clear puzzle before liking"})
		return
	}
	if !hasString(p.LikedBy, u.UserID) {
		p.LikedBy = append(p.LikedBy, u.UserID)
		p.Likes++
		_ = s.persistLocked()
	}
	writeJSON(w, http.StatusOK, struct {
		OK       bool   `json:"ok"`
		PuzzleID string `json:"puzzle_id"`
		Likes    int    `json:"likes"`
	}{OK: true, PuzzleID: p.PuzzleID, Likes: p.Likes})
}

func (s *Service) applyPuzzleSettlementLocked(payload SettlementPayload) {
	if payload.Mode != "workshop_puzzle" || payload.PuzzleID == "" {
		return
	}
	p, exists := s.puzzles[payload.PuzzleID]
	if !exists || p.SpecRevision != payload.PuzzleSpecRev {
		return
	}
	for _, ps := range payload.Players {
		if !ps.Won {
			continue
		}
		if payload.IsAuthorVerify && p.AuthorUserID == ps.UserID && p.SpecRevision == payload.PuzzleSpecRev {
			p.Status = "published"
		}
		if !hasString(p.ClearedBy, ps.UserID) {
			p.ClearedBy = append(p.ClearedBy, ps.UserID)
			p.Clears++
		}
	}
}
