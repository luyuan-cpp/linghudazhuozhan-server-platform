package lobby

// All three functions require Service.mu. Only a pending cosmetic is reserved,
// never permanent ownership or a payment. The room holds its own snapshot for
// reconnects until settlement, while subsequent rooms use the permanent outfit.
func (s *Service) reserveTrialsLocked(members []RoomMember) (map[string]string, bool) {
	pending := make(map[string]string)
	for _, m := range members {
		u := s.users[m.UserID]
		if u == nil || u.SingleMatchTrialItem == "" {
			continue
		}
		if s.trialStarts[m.UserID] {
			return nil, false
		}
		item := s.itemByID[u.SingleMatchTrialItem]
		// Wait for a room in which this hero-specific costume can actually be worn.
		if item.HeroID != "" && item.HeroID != u.SelectedHeroID {
			continue
		}
		pending[m.UserID] = u.SingleMatchTrialItem
	}
	for id := range pending {
		s.trialStarts[id] = true
	}
	return pending, true
}

func (s *Service) releaseTrialsLocked(pending map[string]string) {
	for id := range pending {
		delete(s.trialStarts, id)
	}
}

func (s *Service) consumeTrialsLocked(pending map[string]string) {
	for id, item := range pending {
		if u := s.users[id]; u != nil && u.SingleMatchTrialItem == item {
			u.SingleMatchTrialItem = ""
		}
	}
}
