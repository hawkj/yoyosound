package prompt

import "testing"

// jerseyClubStyle is a short style label for tests (full MurekaPrompt from stylemap).
const jerseyClubStyle = "Jersey Club"

const jerseyClubPrompt = "Drill-influenced Jersey Club / aggressive / bouncy / sliding 808 / chopped vocal stabs / dark drill energy / hard-hitting"

func TestBuildSongPromptTemplateCommaJoin(t *testing.T) {
	cases := []struct {
		name string
		in   Inputs
		want string
	}{
		{"empty", Inputs{}, ""},
		{"title_only_ignored", Inputs{SongTitle: "8哥nb"}, ""},
		{"user_only", Inputs{UserPrompt: "hip-pop风格"}, "hip-pop风格"},
		{"title_user_title_ignored", Inputs{SongTitle: "T", UserPrompt: "U"}, "U"},
		{"style_user", Inputs{StyleLabel: jerseyClubStyle, UserPrompt: "slow"}, jerseyClubPrompt + ", slow"},
		{"title_style_user_title_ignored", Inputs{SongTitle: "A", StyleLabel: jerseyClubStyle, UserPrompt: "B"}, jerseyClubPrompt + ", B"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Build(tc.in)
			if err != nil {
				t.Fatal(err)
			}
			if got.PromptFinal != tc.want {
				t.Fatalf("PromptFinal: got %q want %q", got.PromptFinal, tc.want)
			}
		})
	}
}
