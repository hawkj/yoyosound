package stylemap

type Style struct {
	ID          string
	Label       string
	MurekaPrompt string
}

var Styles = []Style{
	{ID: "cn_pop", Label: "华语流行", MurekaPrompt: "华语流行"},
	{ID: "lyrical_rnb", Label: "抒情R&B", MurekaPrompt: "抒情R&B"},
	{ID: "emo_pop", Label: "emo pop", MurekaPrompt: "emo pop"},
	{ID: "city_love_song", Label: "城市情歌", MurekaPrompt: "城市情歌"},
	{ID: "ost_style", Label: "OST风格歌曲", MurekaPrompt: "OST风格歌曲"},
	{ID: "melodic_rap", Label: "Melodic Rap（旋律说唱）", MurekaPrompt: "Melodic Rap（旋律说唱）"},
	{ID: "trap", Label: "Trap", MurekaPrompt: "Trap"},
	{ID: "drill", Label: "Drill", MurekaPrompt: "Drill"},
	{ID: "emo_rap", Label: "Emo Rap", MurekaPrompt: "Emo Rap"},
	{ID: "campus_rap", Label: "校园说唱", MurekaPrompt: "校园说唱"},
	{ID: "guochao_rap", Label: "国潮说唱", MurekaPrompt: "国潮说唱"},
	{ID: "ancient_style", Label: "古风歌", MurekaPrompt: "古风歌"},
	{ID: "guofeng_pop", Label: "国风流行", MurekaPrompt: "国风流行"},
	{ID: "opera_mix", Label: "戏腔融合", MurekaPrompt: "戏腔融合"},
	{ID: "dunhuang_style", Label: "敦煌风", MurekaPrompt: "敦煌风"},
	{ID: "shanhaijing_style", Label: "山海经风", MurekaPrompt: "山海经风"},
	{ID: "cyber_guofeng", Label: "赛博国风", MurekaPrompt: "赛博国风"},
	{ID: "guofeng_edm", Label: "国风电子舞曲", MurekaPrompt: "国风电子舞曲"},
	{ID: "edm", Label: "EDM", MurekaPrompt: "EDM"},
	{ID: "future_bass", Label: "Future Bass", MurekaPrompt: "Future Bass"},
	{ID: "house", Label: "House", MurekaPrompt: "House"},
	{ID: "phonk", Label: "Phonk", MurekaPrompt: "Phonk"},
	{ID: "hyperpop", Label: "Hyperpop", MurekaPrompt: "Hyperpop"},
	{ID: "neo_soul", Label: "Neo-Soul", MurekaPrompt: "Neo-Soul"},
	{ID: "lofi_rnb", Label: "Lo-fi R&B", MurekaPrompt: "Lo-fi R&B"},
	{ID: "chill_rnb", Label: "Chill R&B", MurekaPrompt: "Chill R&B"},
	{ID: "emo_rock", Label: "Emo Rock", MurekaPrompt: "Emo Rock"},
	{ID: "campus_band", Label: "校园乐队风", MurekaPrompt: "校园乐队风"},
	{ID: "pop_rock", Label: "流行摇滚", MurekaPrompt: "流行摇滚"},
}

func Labels() []string {
	out := make([]string, 0, len(Styles))
	for _, s := range Styles {
		out = append(out, s.Label)
	}
	return out
}

func ByLabel(label string) (Style, bool) {
	for _, s := range Styles {
		if s.Label == label {
			return s, true
		}
	}
	return Style{}, false
}

