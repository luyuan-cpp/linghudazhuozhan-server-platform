package lobby

import (
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strings"
)

// Public fields only. Ownership stays local to the platform service.
type Challenge struct {
	Code        string `json:"code"`
	Persona     string `json:"persona"`
	Seconds     int    `json:"seconds"`
	Advisor     bool   `json:"advisor"`
	Banter      bool   `json:"banter"`
	Title       string `json:"title"`
	Difficulty  string `json:"difficulty"`
	Affix       string `json:"affix"`
	PuzzleID    string `json:"puzzle_id,omitempty"`
	Revision    int    `json:"revision,omitempty"`
	BubbleLimit int    `json:"bubble_limit,omitempty"`
}

type savedChallenge struct {
	Owner string    `json:"owner"`
	Rules Challenge `json:"rules"`
}

// Two curated name parts let players name a template without publishing free text.
func (c Challenge) validPreset() bool {
	runes := []rune(c.Title)
	if len(runes) != 4 || c.Code != "" || c.PuzzleID != "" || c.Revision != 0 || c.BubbleLimit != 0 {
		return false
	}
	switch string(runes[:2]) {
	case "青竹", "月下", "金葫", "春风":
	default:
		return false
	}
	switch string(runes[2:]) {
	case "奇阵", "追影", "破局", "试剑":
	default:
		return false
	}
	switch c.Affix {
	case "standard", "speed_festival", "chain_fire", "treasure_drop":
	default:
		return false
	}
	return (c.Persona == "rusher" || c.Persona == "farmer" || c.Persona == "trickster") &&
		c.Difficulty == normalizeBotDifficulty(c.Difficulty) && (c.Seconds == 60 || c.Seconds == 90 || c.Seconds == 120)
}

func (s *Service) challengeLocked(code string) (Challenge, bool) {
	item, ok := s.challenges[code]
	c := item.Rules
	if !ok || c.Code != code || code == "" {
		return Challenge{}, false
	}
	if c.PuzzleID != "" {
		p := s.puzzles[c.PuzzleID]
		if p == nil || p.Status != "published" || p.SpecRevision != c.Revision {
			return Challenge{}, false
		}
	}
	return c, true
}

// Issue revision-bound codes for existing and newly self-verified boards. A draft
// never resolves and editing an already shared puzzle invalidates the old link.
func (s *Service) challengeMenuLocked(owner string) ([]Challenge, bool) {
	out := make([]Challenge, 0)
	indexed := make(map[string]bool)
	for code, item := range s.challenges {
		c, ok := s.challengeLocked(code)
		if !ok {
			continue
		}
		if c.PuzzleID != "" {
			indexed[c.PuzzleID] = true
		} else if owner != item.Owner {
			continue
		}
		out = append(out, c)
	}
	var added []string
	for _, p := range s.puzzles {
		if p.Status != "published" || indexed[p.PuzzleID] {
			continue
		}
		code := s.newCodeLocked()
		if code == "" {
			for _, k := range added {
				delete(s.challenges, k)
			}
			return nil, false
		}
		title := "道友残局"
		if strings.HasPrefix(p.PuzzleID, "puz_official_") {
			title = p.Title
		}
		c := Challenge{Code: code, Title: title, PuzzleID: p.PuzzleID, Revision: p.SpecRevision, BubbleLimit: p.BubbleLimit, Seconds: 120}
		s.challenges[code] = savedChallenge{Rules: c}
		added = append(added, code)
		out = append(out, c)
	}
	if len(added) > 0 && s.persistLocked() != nil {
		for _, k := range added {
			delete(s.challenges, k)
		}
		return nil, false
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].PuzzleID != out[j].PuzzleID {
			return out[i].PuzzleID < out[j].PuzzleID
		}
		return out[i].Code < out[j].Code
	})
	if len(out) > 100 {
		out = out[:100]
	}
	return out, true
}

func (s *Service) handleChallenges(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		friendError(w, 405, "post required")
		return
	}
	var req struct {
		Action   string    `json:"action"`
		Template Challenge `json:"template"`
		Code     string    `json:"code"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
		friendError(w, 400, "bad request")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.authUserLocked(r)
	if !ok {
		friendError(w, 401, "login required")
		return
	}
	switch req.Action {
	case "menu":
		out, ok := s.challengeMenuLocked(u.UserID)
		if !ok {
			friendError(w, 503, "catalog unavailable")
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "challenges": out})
	case "save":
		c := req.Template
		if !c.validPreset() {
			friendError(w, 400, "invalid preset")
			return
		}
		count := 0
		for _, item := range s.challenges {
			if item.Owner != u.UserID {
				continue
			}
			count++
			existing := item.Rules
			existing.Code = ""
			if existing == c {
				writeJSON(w, 200, map[string]any{"ok": true, "challenge": item.Rules})
				return
			}
		}
		if count >= 12 {
			friendError(w, 409, "template limit")
			return
		}
		c.Code = s.newCodeLocked()
		if c.Code == "" {
			friendError(w, 503, "code unavailable")
			return
		}
		s.challenges[c.Code] = savedChallenge{Owner: u.UserID, Rules: c}
		if s.persistLocked() != nil {
			delete(s.challenges, c.Code)
			friendError(w, 503, "save unavailable")
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "challenge": c})
	case "remove":
		item, ok := s.challenges[req.Code]
		if !ok || item.Owner != u.UserID {
			friendError(w, 404, "not found")
			return
		}
		delete(s.challenges, req.Code)
		if s.persistLocked() != nil {
			s.challenges[req.Code] = item
			friendError(w, 503, "save unavailable")
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	default:
		friendError(w, 400, "unknown action")
	}
}

// The editor never needs other authors' private data or a global feed.
// Use the same revision-bound codes as the public challenge catalog.
func (s *Service) handleMyPuzzles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		friendError(w, 405, "POST required")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.authUserLocked(r)
	if !ok {
		friendError(w, 401, "unauthorized")
		return
	}
	type entry struct {
		WorkshopPuzzle
		Code string `json:"challenge_code"`
	}
	items := make([]entry, 0, 10)
	published := false
	for _, p := range s.puzzles {
		if p.AuthorUserID != u.UserID {
			continue
		}
		v := *p
		v.ClearedBy, v.LikedBy = nil, nil
		items = append(items, entry{WorkshopPuzzle: v})
		if p.Status == "published" {
			published = true
		}
	}
	if published {
		if _, ok = s.challengeMenuLocked(u.UserID); !ok {
			friendError(w, 503, "codes unavailable")
			return
		}
		codes := map[string]string{}
		for code, job := range s.challenges {
			if job.Rules.PuzzleID != "" {
				if c, valid := s.challengeLocked(code); valid {
					codes[c.PuzzleID] = code
				}
			}
		}
		for i := range items {
			items[i].Code = codes[items[i].PuzzleID]
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].PuzzleID < items[j].PuzzleID })
	writeJSON(w, 200, map[string]any{"ok": true, "puzzles": items})
}
