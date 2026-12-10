package fairplay

import "fmt"

// Redlines defines non-negotiable player experience and fair monetization guarantees.
type Redlines struct {
	ZeroPayToWin            bool `json:"zero_pay_to_win"`
	ZeroGacha               bool `json:"zero_gacha"`
	ZeroStaminaGate         bool `json:"zero_stamina_gate"`
	ZeroForcedDaily         bool `json:"zero_forced_daily"`
	ZeroP2WLeaderboard      bool `json:"zero_p2w_leaderboard"`
	PassNeverExpires        bool `json:"pass_never_expires"`
	NoForcedInterstitialAds bool `json:"no_forced_interstitial_ads"`
}

type HeroDef struct {
	HeroID      string  `json:"hero_id"`
	Name        string  `json:"name"`
	Title       string  `json:"title"`
	PortraitKey string  `json:"portrait_key"`
	FreeUnlock  bool    `json:"free_unlock"`
	BaseSpeed   float64 `json:"base_speed"`
	BaseBubbles int     `json:"base_bubbles"`
	BasePower   int     `json:"base_power"`
	CombatBonus int     `json:"combat_bonus"`
}

type ModeDef struct {
	ModeID     string `json:"mode_id"`
	Name       string `json:"name"`
	Summary    string `json:"summary"`
	MinPlayers int    `json:"min_players"`
	MaxPlayers int    `json:"max_players"`
	DurationS  int    `json:"duration_sec"`
}

type AffixDef struct {
	AffixID     string `json:"affix_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Symmetric   bool   `json:"symmetric"`
}

type ShopItem struct {
	ItemID           string `json:"item_id"`
	Name             string `json:"name"`
	Category         string `json:"category"` // bubble_skin, wardrobe, room_resonance, entrance_banner, mvp_emote, avatar_frame, emote_pack, companion, mount_skin, dye_palette, social_pact, party_pass, celebration_consumable, duel_scroll, supporter_badge, pc_console_dlc, minigame_privilege
	Tier             string `json:"tier"`     // all_platform_cosmetic, pc_console_dlc, minigame_privilege
	HeroID           string `json:"hero_id"`
	AssetKey         string `json:"asset_key"`
	PriceJade        int    `json:"price_jade"`
	CombatBonus      int    `json:"combat_bonus"` // MUST always be 0
	IsGacha          bool   `json:"is_gacha"`     // MUST always be false
	TeamSharedVisual bool   `json:"team_shared_visual"`
	HostSharedDLC    bool   `json:"host_shared_dlc"`
	Giftable         bool   `json:"giftable"`
	TrialEligible    bool   `json:"trial_eligible"`
	Consumable       bool   `json:"consumable"`
	PassDays         int    `json:"pass_days"`
}

type ChoiceBoxDef struct {
	BoxID        string   `json:"box_id"`
	Name         string   `json:"name"`
	CandidateIDs []string `json:"candidate_ids"`
	PriceJade    int      `json:"price_jade"`
	CombatBonus  int      `json:"combat_bonus"` // MUST always be 0
	IsGacha      bool     `json:"is_gacha"`     // MUST always be false
}

type ExpeditionChapterDef struct {
	ChapterID         string `json:"chapter_id"`
	Name              string `json:"name"`
	BossName          string `json:"boss_name"`
	FreeAccess        bool   `json:"free_access"`
	RequiredDLCItemID string `json:"required_dlc_item_id"`
	HostSharedDLC     bool   `json:"host_shared_dlc"`
}

type BundleDef struct {
	BundleID        string   `json:"bundle_id"`
	Name            string   `json:"name"`
	ItemIDs         []string `json:"item_ids"`
	DiscountPercent int      `json:"discount_percent"` // e.g., 15 => 85% completion pricing on missing items only
	CombatBonus     int      `json:"combat_bonus"`
	IsGacha         bool     `json:"is_gacha"`
}

type PassTier struct {
	Level         int    `json:"level"`
	RequiredXP    int    `json:"required_xp"`
	FreeCoins     int    `json:"free_coins"`
	PremiumItemID string `json:"premium_item_id"`
	PremiumCoins  int    `json:"premium_coins"`
}

type TravelPassDef struct {
	PassID       string     `json:"pass_id"`
	Name         string     `json:"name"`
	NeverExpires bool       `json:"never_expires"` // MUST always be true
	PriceJade    int        `json:"price_jade"`
	CombatBonus  int        `json:"combat_bonus"`
	Tiers        []PassTier `json:"tiers"`
}

type SeasonDef struct {
	SeasonID   string `json:"season_id"`
	CycleOrder int    `json:"cycle_order"`
	Name       string `json:"name"`
	ThemeAffix string `json:"theme_affix"`
	BadgeID    string `json:"badge_id"`
	BadgeName  string `json:"badge_name"`
	MaxPoints  int    `json:"max_points"`
}

type WorkshopTileSkinDef struct {
	ItemID    string `json:"item_id"`
	ThemeKey  string `json:"theme_key"`
	Name      string `json:"name"`
	PriceJade int    `json:"price_jade"`
}

type Catalog struct {
	Redlines           Redlines               `json:"redlines"`
	Heroes             []HeroDef              `json:"heroes"`
	Modes              []ModeDef              `json:"modes"`
	Affixes            []AffixDef             `json:"affixes"`
	ShopItems          []ShopItem             `json:"shop_items"`
	Bundles            []BundleDef            `json:"bundles"`
	ChoiceBoxes        []ChoiceBoxDef         `json:"choice_boxes"`
	ExpeditionChapters []ExpeditionChapterDef `json:"expedition_chapters"`
	Seasons            []SeasonDef            `json:"seasons"`
	TravelPass         []TravelPassDef        `json:"travel_pass"`
}

func DefaultCatalog() Catalog {
	return Catalog{
		Redlines: Redlines{
			ZeroPayToWin:            true,
			ZeroGacha:               true,
			ZeroStaminaGate:         true,
			ZeroForcedDaily:         true,
			ZeroP2WLeaderboard:      true,
			PassNeverExpires:        true,
			NoForcedInterstitialAds: true,
		},
		Heroes: []HeroDef{
			{HeroID: "guan_yu", Name: "关羽", Title: "赤面青龙刀", PortraitKey: "ui/spring-festival-v6/portrait_role_1_spring.png", FreeUnlock: true, BaseSpeed: 4.2, BaseBubbles: 2, BasePower: 2, CombatBonus: 0},
			{HeroID: "lin_chong", Name: "林冲", Title: "豹头丈八矛", PortraitKey: "ui/spring-festival-v6/portrait_role_2_spring.png", FreeUnlock: true, BaseSpeed: 4.2, BaseBubbles: 2, BasePower: 2, CombatBonus: 0},
			{HeroID: "sun_wukong", Name: "孙悟空", Title: "齐天金箍棒", PortraitKey: "ui/spring-festival-v6/portrait_role_3_spring.png", FreeUnlock: true, BaseSpeed: 4.2, BaseBubbles: 2, BasePower: 2, CombatBonus: 0},
			{HeroID: "zhao_yun", Name: "赵云", Title: "银盔亮银枪", PortraitKey: "ui/spring-festival-v6/portrait_role_4_spring.png", FreeUnlock: true, BaseSpeed: 4.2, BaseBubbles: 2, BasePower: 2, CombatBonus: 0},
		},
		Modes: []ModeDef{
			{ModeID: "classic_pvp", Name: "经典泡泡竞技", Summary: "1-4人随时开局，单人自动配演武傀儡，纯技术走位与连爆", MinPlayers: 1, MaxPlayers: 4, DurationS: 180},
			{ModeID: "bun_grab", Name: "抢包山", Summary: "夺取灵包护送回阵，先得3分或倒计时领先获胜", MinPlayers: 1, MaxPlayers: 4, DurationS: 180},
			{ModeID: "box_push", Name: "推箱大战", Summary: "推动木箱卡位压制与触发机关", MinPlayers: 1, MaxPlayers: 4, DurationS: 180},
			{ModeID: "soccer_kick", Name: "踢泡足球", Summary: "踢飞水泡远程封路与连环引爆", MinPlayers: 1, MaxPlayers: 4, DurationS: 180},
			{ModeID: "coop_expedition", Name: "合作探险", Summary: "1-4人弹性共斗：露玉水团双波+盘龙铜灯兽首领", MinPlayers: 1, MaxPlayers: 4, DurationS: 240},
		},
		Affixes: []AffixDef{
			{AffixID: "standard", Name: "经典标准", Description: "原汁原味均衡节奏", Symmetric: true},
			{AffixID: "speed_festival", Name: "疾风贺岁", Description: "全员移速+20%，走位博弈更紧凑", Symmetric: true},
			{AffixID: "chain_fire", Name: "连环爆竹", Description: "全员初始威力+1且引信缩短至2.1秒", Symmetric: true},
			{AffixID: "treasure_drop", Name: "招财宝匣", Description: "箱体道具掉率提升至65%并自带2枚铜针", Symmetric: true},
		},
		ShopItems: []ShopItem{
			{ItemID: "perm_ad_free_card", Name: "永久免广告特权卡", Category: "minigame_privilege", Tier: "minigame_privilege", AssetKey: "ui/spring-festival-v6/primary_btn_spring.png", PriceJade: 180, CombatBonus: 0, IsGacha: false, Giftable: false},
			{ItemID: "dlc_spring_expedition_pack", Name: "招财秘境扩展包 DLC", Category: "pc_console_dlc", Tier: "pc_console_dlc", AssetKey: "ui/spring-festival-v6/lobby_room_bg_spring.png", PriceJade: 400, CombatBonus: 0, IsGacha: false, HostSharedDLC: true, Giftable: true},
			{ItemID: "bubble_1189", Name: "春雷灯笼糖泡", Category: "bubble_skin", Tier: "all_platform_cosmetic", AssetKey: "effects/bubbles/skins/1189/00.png", PriceJade: 120, CombatBonus: 0, IsGacha: false, Giftable: true, TrialEligible: true},
			{ItemID: "bubble_1445", Name: "金龙贺岁糖泡", Category: "bubble_skin", Tier: "all_platform_cosmetic", AssetKey: "effects/bubbles/skins/1445/00.png", PriceJade: 150, CombatBonus: 0, IsGacha: false, Giftable: true, TrialEligible: true},
			{ItemID: "outfit_guan_yu_vermilion", Name: "关羽·朱绢暖金", Category: "wardrobe", Tier: "all_platform_cosmetic", HeroID: "guan_yu", AssetKey: "ui/spring-wardrobe-portraits-v1/guan-yu/sunset.png", PriceJade: 120, CombatBonus: 0, IsGacha: false, Giftable: true, TrialEligible: true},
			{ItemID: "outfit_guan_yu_indigo", Name: "关羽·靛绢银边", Category: "wardrobe", Tier: "all_platform_cosmetic", HeroID: "guan_yu", AssetKey: "ui/spring-wardrobe-portraits-v1/guan-yu/moon.png", PriceJade: 120, CombatBonus: 0, IsGacha: false, Giftable: true, TrialEligible: true},
			{ItemID: "outfit_lin_chong_vermilion", Name: "林冲·朱绢暖金", Category: "wardrobe", Tier: "all_platform_cosmetic", HeroID: "lin_chong", AssetKey: "ui/spring-wardrobe-portraits-v1/lin-chong/sunset.png", PriceJade: 120, CombatBonus: 0, IsGacha: false, Giftable: true, TrialEligible: true},
			{ItemID: "outfit_sun_wukong_vermilion", Name: "孙悟空·朱绢暖金", Category: "wardrobe", Tier: "all_platform_cosmetic", HeroID: "sun_wukong", AssetKey: "ui/spring-wardrobe-portraits-v1/sun-wukong/sunset.png", PriceJade: 120, CombatBonus: 0, IsGacha: false, Giftable: true, TrialEligible: true},
			{ItemID: "outfit_zhao_yun_indigo", Name: "赵云·靛绢银边", Category: "wardrobe", Tier: "all_platform_cosmetic", HeroID: "zhao_yun", AssetKey: "ui/spring-wardrobe-portraits-v1/zhao-yun/moon.png", PriceJade: 120, CombatBonus: 0, IsGacha: false, Giftable: true, TrialEligible: true},
			{ItemID: "resonance_spring_wealth_hall", Name: "招财聚宝道场主题", Category: "room_resonance", Tier: "all_platform_cosmetic", AssetKey: "ui/spring-festival-v6/login_bg_spring.png", PriceJade: 180, CombatBonus: 0, IsGacha: false, TeamSharedVisual: true, Giftable: true, TrialEligible: true},
			{ItemID: "banner_golden_ingot", Name: "金元宝入场战旗", Category: "entrance_banner", Tier: "all_platform_cosmetic", AssetKey: "ui/title-plaque.png", PriceJade: 90, CombatBonus: 0, IsGacha: false, Giftable: true},
			{ItemID: "mvp_dragon_lantern", Name: "盘龙铜灯结算动作", Category: "mvp_emote", Tier: "all_platform_cosmetic", AssetKey: "creatures/spring-festival-boss-arrival-v1/arrival-01.png", PriceJade: 100, CombatBonus: 0, IsGacha: false, Giftable: true},
			{ItemID: "frame_fu_window", Name: "福字窗花头像框", Category: "avatar_frame", Tier: "all_platform_cosmetic", AssetKey: "ui/spring-festival-v6/seat_card_spring.png", PriceJade: 60, CombatBonus: 0, IsGacha: false, Giftable: true},
			{ItemID: "emote_pack_wealth", Name: "招财纳福联机表情包", Category: "emote_pack", Tier: "all_platform_cosmetic", AssetKey: "ui/spring-mode-badges-v1/classic.png", PriceJade: 60, CombatBonus: 0, IsGacha: false, Giftable: true},
			{ItemID: "companion_jade_panda", Name: "玉掌竹熊（0数值双阶段灵伴）", Category: "companion", Tier: "all_platform_cosmetic", AssetKey: "ui/spring-mode-badges-v1/adventure.png", PriceJade: 120, CombatBonus: 0, IsGacha: false, Giftable: true, TrialEligible: true},
			{ItemID: "companion_cloud_alpaca", Name: "云绒羊驼（0数值双阶段灵伴）", Category: "companion", Tier: "all_platform_cosmetic", AssetKey: "ui/spring-mode-badges-v1/bun.png", PriceJade: 120, CombatBonus: 0, IsGacha: false, Giftable: true, TrialEligible: true},
			{ItemID: "mount_golden_pumpkin_cart", Name: "金南瓜福车（局内道具变身座驾）", Category: "mount_skin", Tier: "all_platform_cosmetic", AssetKey: "ui/spring-mode-badges-v1/soccer.png", PriceJade: 120, CombatBonus: 0, IsGacha: false, Giftable: true, TrialEligible: true},
			{ItemID: "mount_jade_spring_basin", Name: "涌泉玉盆（局内道具变身座驾）", Category: "mount_skin", Tier: "all_platform_cosmetic", AssetKey: "ui/spring-mode-badges-v1/push.png", PriceJade: 120, CombatBonus: 0, IsGacha: false, Giftable: true, TrialEligible: true},
			{ItemID: "dye_vermilion_gold", Name: "织锦朱砂金染色卡", Category: "dye_palette", Tier: "all_platform_cosmetic", AssetKey: "ui/spring-wardrobe-portraits-v1/guan-yu/sunset.png", PriceJade: 60, CombatBonus: 0, IsGacha: false, Giftable: true, TrialEligible: true},
			{ItemID: "dye_celadon_frost", Name: "天青月白染色卡", Category: "dye_palette", Tier: "all_platform_cosmetic", AssetKey: "ui/spring-wardrobe-portraits-v1/zhao-yun/moon.png", PriceJade: 60, CombatBonus: 0, IsGacha: false, Giftable: true, TrialEligible: true},
			{ItemID: "pact_sworn_bond", Name: "同心搭子/金兰契约帖（1人买双人用）", Category: "social_pact", Tier: "all_platform_cosmetic", AssetKey: "ui/spring-room-team-choice-v1/red-vermilion-bird.png", PriceJade: 120, CombatBonus: 0, IsGacha: false, Giftable: true},
			{ItemID: "party_host_pass_30d", Name: "派对房主轻享卡（30天·双词缀房+周3次试穿）", Category: "party_pass", Tier: "all_platform_cosmetic", AssetKey: "ui/spring-festival-v6/primary_btn_spring.png", PriceJade: 180, CombatBonus: 0, IsGacha: false, PassDays: 30},
			{ItemID: "party_host_pass_90d", Name: "派对房主季享卡（90天·双词缀房+周3次试穿）", Category: "party_pass", Tier: "all_platform_cosmetic", AssetKey: "ui/spring-festival-v6/primary_btn_spring.png", PriceJade: 480, CombatBonus: 0, IsGacha: false, PassDays: 90},
			{ItemID: "item_celebration_firework", Name: "全房同乐庆功烟花（全房沾喜气领外观币）", Category: "celebration_consumable", Tier: "all_platform_cosmetic", AssetKey: "ui/spring-festival-v1/ornaments/lantern.png", PriceJade: 20, CombatBonus: 0, IsGacha: false, Consumable: true},
			{ItemID: "item_golden_duel_scroll", Name: "朱金公开战帖（金色横幅公开围观·0对赌）", Category: "duel_scroll", Tier: "all_platform_cosmetic", AssetKey: "ui/title-plaque.png", PriceJade: 20, CombatBonus: 0, IsGacha: false, Consumable: true},
			{ItemID: "workshop_tile_wealth_temple", Name: "招财庙会工坊地砖皮肤包（0数值残局装饰）", Category: "workshop_tile", Tier: "all_platform_cosmetic", AssetKey: "ui/spring-festival-v1/courtyard/master-v1.png", PriceJade: 120, CombatBonus: 0, IsGacha: false, Giftable: true},
			{ItemID: "tea_for_dev_badge", Name: "请作者喝杯热茶（纯纪念徽章）", Category: "supporter_badge", Tier: "all_platform_cosmetic", AssetKey: "ui/paper-card.png", PriceJade: 60, CombatBonus: 0, IsGacha: false},
		},
		Bundles: []BundleDef{
			{
				BundleID:        "bundle_spring_wealth_set",
				Name:            "招财纳福新春礼盒（缺件85折补齐）",
				ItemIDs:         []string{"bubble_1189", "bubble_1445", "resonance_spring_wealth_hall", "frame_fu_window"},
				DiscountPercent: 15,
				CombatBonus:     0,
				IsGacha:         false,
			},
			{
				BundleID:        "bundle_companion_and_cart_set",
				Name:            "灵伴福车欢聚礼盒（缺件85折补齐）",
				ItemIDs:         []string{"companion_jade_panda", "mount_golden_pumpkin_cart", "dye_vermilion_gold"},
				DiscountPercent: 15,
				CombatBonus:     0,
				IsGacha:         false,
			},
		},
		ChoiceBoxes: []ChoiceBoxDef{
			{
				BoxID:        "choice_spring_treasure_box",
				Name:         "新春秘宝四选一自选匣（明码任选·绝不抽卡）",
				CandidateIDs: []string{"bubble_1189", "bubble_1445", "companion_jade_panda", "mount_golden_pumpkin_cart"},
				PriceJade:    120,
				CombatBonus:  0,
				IsGacha:      false,
			},
		},
		ExpeditionChapters: []ExpeditionChapterDef{
			{ChapterID: "ch1_dragon_lantern", Name: "第一章·盘龙灯会", BossName: "盘龙铜灯兽", FreeAccess: true, HostSharedDLC: false},
			{ChapterID: "ch2_clockwork_kiln", Name: "第二章·机关古窑（房主买全房玩）", BossName: "机关炉魁", FreeAccess: false, RequiredDLCItemID: "dlc_spring_expedition_pack", HostSharedDLC: true},
			{ChapterID: "ch3_jade_bay_palace", Name: "第三章·海湾水宫（房主买全房玩）", BossName: "潮玉龙君", FreeAccess: false, RequiredDLCItemID: "dlc_spring_expedition_pack", HostSharedDLC: true},
		},
		Seasons: []SeasonDef{
			{SeasonID: "s1_spring_wealth", CycleOrder: 1, Name: "第一季·招财新春", ThemeAffix: "treasure_drop", BadgeID: "badge_s1_spring_wealth", BadgeName: "招财初启印", MaxPoints: 12},
			{SeasonID: "s2_clockwork_kiln", CycleOrder: 2, Name: "第二季·机关古窑", ThemeAffix: "chain_fire", BadgeID: "badge_s2_clockwork_kiln", BadgeName: "炉火连爆印", MaxPoints: 12},
			{SeasonID: "s3_jade_bay", CycleOrder: 3, Name: "第三季·海湾踏浪", ThemeAffix: "speed_festival", BadgeID: "badge_s3_jade_bay", BadgeName: "碧浪疾行印", MaxPoints: 12},
			{SeasonID: "s4_bun_carnival", CycleOrder: 4, Name: "第四季·抢包狂欢", ThemeAffix: "speed_festival", BadgeID: "badge_s4_bun_carnival", BadgeName: "灵包妙手印", MaxPoints: 12},
			{SeasonID: "s5_box_master", CycleOrder: 5, Name: "第五季·推箱奇谋", ThemeAffix: "standard", BadgeID: "badge_s5_box_master", BadgeName: "巧推镇岳印", MaxPoints: 12},
			{SeasonID: "s6_soccer_blaze", CycleOrder: 6, Name: "第六季·踢泡焰火", ThemeAffix: "chain_fire", BadgeID: "badge_s6_soccer_blaze", BadgeName: "焰足飞泡印", MaxPoints: 12},
		},
		TravelPass: []TravelPassDef{
			{
				PassID:       "pass_spring_vol1",
				Name:         "灵葫新春游历卷·第一期（永不过期）",
				NeverExpires: true,
				PriceJade:    240,
				CombatBonus:  0,
				Tiers: []PassTier{
					{Level: 1, RequiredXP: 100, FreeCoins: 80, PremiumItemID: "frame_fu_window", PremiumCoins: 100},
					{Level: 2, RequiredXP: 200, FreeCoins: 100, PremiumItemID: "emote_pack_wealth", PremiumCoins: 120},
					{Level: 3, RequiredXP: 320, FreeCoins: 120, PremiumItemID: "banner_golden_ingot", PremiumCoins: 150},
					{Level: 4, RequiredXP: 460, FreeCoins: 150, PremiumItemID: "mvp_dragon_lantern", PremiumCoins: 180},
					{Level: 5, RequiredXP: 600, FreeCoins: 200, PremiumItemID: "bubble_1445", PremiumCoins: 260},
				},
			},
			{
				PassID:       "pass_lantern_vol2",
				Name:         "盘龙闹灯游历卷·第二期（永不过期书架）",
				NeverExpires: true,
				PriceJade:    180,
				CombatBonus:  0,
				Tiers: []PassTier{
					{Level: 1, RequiredXP: 100, FreeCoins: 80, PremiumItemID: "dye_vermilion_gold", PremiumCoins: 100},
					{Level: 2, RequiredXP: 220, FreeCoins: 110, PremiumItemID: "dye_celadon_frost", PremiumCoins: 120},
					{Level: 3, RequiredXP: 350, FreeCoins: 140, PremiumItemID: "companion_cloud_alpaca", PremiumCoins: 160},
					{Level: 4, RequiredXP: 500, FreeCoins: 180, PremiumItemID: "mount_jade_spring_basin", PremiumCoins: 220},
				},
			},
		},
	}
}

// Validate enforces every non-negotiable player experience and fair-play redline at startup.
func (c Catalog) Validate() error {
	r := c.Redlines
	if !r.ZeroPayToWin || !r.ZeroGacha || !r.ZeroStaminaGate || !r.ZeroForcedDaily ||
		!r.ZeroP2WLeaderboard || !r.PassNeverExpires || !r.NoForcedInterstitialAds {
		return fmt.Errorf("fairplay redline flag violated: %+v", r)
	}
	if len(c.Heroes) < 4 {
		return fmt.Errorf("expected at least 4 free classic heroes, got %d", len(c.Heroes))
	}
	ref := c.Heroes[0]
	for _, h := range c.Heroes {
		if !h.FreeUnlock || h.CombatBonus != 0 {
			return fmt.Errorf("hero %s violates free/0-P2W rule", h.HeroID)
		}
		if h.BaseSpeed != ref.BaseSpeed || h.BaseBubbles != ref.BaseBubbles || h.BasePower != ref.BasePower {
			return fmt.Errorf("hero %s has asymmetric combat stats", h.HeroID)
		}
	}
	itemIndex := make(map[string]ShopItem, len(c.ShopItems))
	for _, it := range c.ShopItems {
		if it.CombatBonus != 0 {
			return fmt.Errorf("shop item %s violates combat_bonus == 0", it.ItemID)
		}
		if it.IsGacha {
			return fmt.Errorf("shop item %s violates is_gacha == false", it.ItemID)
		}
		if it.PriceJade <= 0 {
			return fmt.Errorf("shop item %s must have explicit positive price", it.ItemID)
		}
		itemIndex[it.ItemID] = it
	}
	for _, b := range c.Bundles {
		if b.CombatBonus != 0 || b.IsGacha {
			return fmt.Errorf("bundle %s violates fair-play rules", b.BundleID)
		}
		for _, id := range b.ItemIDs {
			if _, ok := itemIndex[id]; !ok {
				return fmt.Errorf("bundle %s references unknown item %s", b.BundleID, id)
			}
		}
	}
	for _, cb := range c.ChoiceBoxes {
		if cb.CombatBonus != 0 || cb.IsGacha || cb.PriceJade <= 0 {
			return fmt.Errorf("choice box %s violates fair-play rules", cb.BoxID)
		}
		if len(cb.CandidateIDs) < 2 {
			return fmt.Errorf("choice box %s must offer at least 2 explicit options", cb.BoxID)
		}
		seen := make(map[string]bool, len(cb.CandidateIDs))
		for _, id := range cb.CandidateIDs {
			if seen[id] {
				return fmt.Errorf("choice box %s has duplicate candidate %s", cb.BoxID, id)
			}
			seen[id] = true
			if _, ok := itemIndex[id]; !ok {
				return fmt.Errorf("choice box %s references unknown item %s", cb.BoxID, id)
			}
		}
	}
	freeChapters := 0
	for _, ch := range c.ExpeditionChapters {
		if ch.FreeAccess {
			freeChapters++
		} else {
			if _, ok := itemIndex[ch.RequiredDLCItemID]; !ok {
				return fmt.Errorf("chapter %s references unknown DLC item %s", ch.ChapterID, ch.RequiredDLCItemID)
			}
		}
	}
	if len(c.ExpeditionChapters) > 0 && freeChapters == 0 {
		return fmt.Errorf("expedition chapters must include at least one free starter chapter")
	}
	if len(c.Seasons) > 0 {
		seenS := make(map[string]bool, len(c.Seasons))
		for _, sd := range c.Seasons {
			if sd.SeasonID == "" || sd.BadgeID == "" || sd.MaxPoints <= 0 || seenS[sd.SeasonID] {
				return fmt.Errorf("invalid or duplicate season %+v", sd)
			}
			seenS[sd.SeasonID] = true
		}
	}
	seenPass := make(map[string]bool, len(c.TravelPass))
	for _, tp := range c.TravelPass {
		if !tp.NeverExpires || tp.CombatBonus != 0 || len(tp.Tiers) == 0 {
			return fmt.Errorf("travel pass %s must never expire, have 0 combat bonus, and define tiers", tp.PassID)
		}
		if seenPass[tp.PassID] {
			return fmt.Errorf("duplicate travel pass id %s", tp.PassID)
		}
		seenPass[tp.PassID] = true
	}
	return nil
}
