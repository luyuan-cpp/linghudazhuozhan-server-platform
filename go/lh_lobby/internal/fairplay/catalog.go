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
	Category         string `json:"category"` // bubble_skin, wardrobe, room_resonance, entrance_banner, mvp_emote, avatar_frame, emote_pack, pc_console_dlc, minigame_privilege
	Tier             string `json:"tier"`     // all_platform_cosmetic, pc_console_dlc, minigame_privilege
	HeroID           string `json:"hero_id"`
	AssetKey         string `json:"asset_key"`
	PriceJade        int    `json:"price_jade"`
	CombatBonus      int    `json:"combat_bonus"` // MUST always be 0
	IsGacha          bool   `json:"is_gacha"`     // MUST always be false
	TeamSharedVisual bool   `json:"team_shared_visual"`
	HostSharedDLC    bool   `json:"host_shared_dlc"`
	Giftable         bool   `json:"giftable"`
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

type Catalog struct {
	Redlines   Redlines        `json:"redlines"`
	Heroes     []HeroDef       `json:"heroes"`
	Modes      []ModeDef       `json:"modes"`
	Affixes    []AffixDef      `json:"affixes"`
	ShopItems  []ShopItem      `json:"shop_items"`
	Bundles    []BundleDef     `json:"bundles"`
	TravelPass []TravelPassDef `json:"travel_pass"`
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
			{ItemID: "bubble_1189", Name: "春雷灯笼糖泡", Category: "bubble_skin", Tier: "all_platform_cosmetic", AssetKey: "effects/bubbles/skins/1189/00.png", PriceJade: 120, CombatBonus: 0, IsGacha: false, Giftable: true},
			{ItemID: "bubble_1445", Name: "金龙贺岁糖泡", Category: "bubble_skin", Tier: "all_platform_cosmetic", AssetKey: "effects/bubbles/skins/1445/00.png", PriceJade: 150, CombatBonus: 0, IsGacha: false, Giftable: true},
			{ItemID: "outfit_guan_yu_vermilion", Name: "关羽·朱绢暖金", Category: "wardrobe", Tier: "all_platform_cosmetic", HeroID: "guan_yu", AssetKey: "ui/spring-wardrobe-portraits-v1/guan-yu-vermilion.png", PriceJade: 120, CombatBonus: 0, IsGacha: false, Giftable: true},
			{ItemID: "outfit_guan_yu_indigo", Name: "关羽·靛绢银边", Category: "wardrobe", Tier: "all_platform_cosmetic", HeroID: "guan_yu", AssetKey: "ui/spring-wardrobe-portraits-v1/guan-yu-indigo.png", PriceJade: 120, CombatBonus: 0, IsGacha: false, Giftable: true},
			{ItemID: "outfit_lin_chong_vermilion", Name: "林冲·朱绢暖金", Category: "wardrobe", Tier: "all_platform_cosmetic", HeroID: "lin_chong", AssetKey: "ui/spring-wardrobe-portraits-v1/lin-chong-vermilion.png", PriceJade: 120, CombatBonus: 0, IsGacha: false, Giftable: true},
			{ItemID: "outfit_sun_wukong_vermilion", Name: "孙悟空·朱绢暖金", Category: "wardrobe", Tier: "all_platform_cosmetic", HeroID: "sun_wukong", AssetKey: "ui/spring-wardrobe-portraits-v1/sun-wukong-vermilion.png", PriceJade: 120, CombatBonus: 0, IsGacha: false, Giftable: true},
			{ItemID: "outfit_zhao_yun_indigo", Name: "赵云·靛绢银边", Category: "wardrobe", Tier: "all_platform_cosmetic", HeroID: "zhao_yun", AssetKey: "ui/spring-wardrobe-portraits-v1/zhao-yun-indigo.png", PriceJade: 120, CombatBonus: 0, IsGacha: false, Giftable: true},
			{ItemID: "resonance_spring_wealth_hall", Name: "招财聚宝道场主题", Category: "room_resonance", Tier: "all_platform_cosmetic", AssetKey: "ui/spring-festival-v6/login_bg_spring.png", PriceJade: 180, CombatBonus: 0, IsGacha: false, TeamSharedVisual: true, Giftable: true},
			{ItemID: "banner_golden_ingot", Name: "金元宝入场战旗", Category: "entrance_banner", Tier: "all_platform_cosmetic", AssetKey: "ui/title-plaque.png", PriceJade: 90, CombatBonus: 0, IsGacha: false, Giftable: true},
			{ItemID: "mvp_dragon_lantern", Name: "盘龙铜灯结算动作", Category: "mvp_emote", Tier: "all_platform_cosmetic", AssetKey: "creatures/spring-festival-boss-arrival-v1/arrival-01.png", PriceJade: 100, CombatBonus: 0, IsGacha: false, Giftable: true},
			{ItemID: "frame_fu_window", Name: "福字窗花头像框", Category: "avatar_frame", Tier: "all_platform_cosmetic", AssetKey: "ui/spring-festival-v6/seat_card_spring.png", PriceJade: 60, CombatBonus: 0, IsGacha: false, Giftable: true},
			{ItemID: "emote_pack_wealth", Name: "招财纳福联机表情包", Category: "emote_pack", Tier: "all_platform_cosmetic", AssetKey: "ui/spring-mode-badges-v1/classic.png", PriceJade: 60, CombatBonus: 0, IsGacha: false, Giftable: true},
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
		},
		TravelPass: []TravelPassDef{
			{
				PassID:       "pass_spring_vol1",
				Name:         "灵葫新春游历卷（永不过期）",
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
	for _, tp := range c.TravelPass {
		if !tp.NeverExpires || tp.CombatBonus != 0 {
			return fmt.Errorf("travel pass %s must never expire and have 0 combat bonus", tp.PassID)
		}
	}
	return nil
}
