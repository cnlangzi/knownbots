package knownbots

import (
	"testing"
)

// newRegistryValidator builds a validator that holds the embedded registry
// and nothing else.
func newRegistryValidator(t *testing.T) *Validator {
	t.Helper()

	v, err := New(WithRoot(t.TempDir()))
	if err != nil {
		t.Fatalf("failed to create the validator: %v", err)
	}
	t.Cleanup(func() { v.Close() })

	return v
}

// TestFindBotByUAPrefersTheLongestMarker checks that the more specific bot
// wins when several markers match the same User-Agent.
func TestFindBotByUAPrefersTheLongestMarker(t *testing.T) {
	v := newRegistryValidator(t)

	tests := []struct {
		name string
		ua   string
		want string
	}{
		{
			name: "the mobile ads bot wins over the ads bot",
			ua:   "Mozilla/5.0 (compatible; AdsBot-Google-Mobile; +http://www.google.com/mobile/adsbot.html)",
			want: "adsbot-mobile",
		},
		{
			name: "the openai ads bot wins over the ads bot",
			ua:   "Mozilla/5.0 (compatible; OAI-AdsBot; +https://openai.com/adsbot.html)",
			want: "oai-adsbot",
		},
		{
			name: "the on page bot wins over the semrush bot",
			ua:   "Mozilla/5.0 (compatible; SemrushBot-SI; +http://www.semrush.com/bot.html)",
			want: "semrushbot-si",
		},
		{
			name: "the swa bot wins over the semrush bot",
			ua:   "Mozilla/5.0 (compatible; SemrushBot-SWA; +http://www.semrush.com/bot.html)",
			want: "semrushbot-swa",
		},
		{
			name: "the backlink bot wins over the semrush bot",
			ua:   "Mozilla/5.0 (compatible; SemrushBot-BA; +http://www.semrush.com/bot.html)",
			want: "semrushbot-ba",
		},
		{
			name: "the ads bot matches its own marker",
			ua:   "Mozilla/5.0 (compatible; AdsBot-Google; +http://www.google.com/adsbot.html)",
			want: "adsbot",
		},
		{
			name: "the google crawler wins over the google inspection tool",
			ua:   "Mozilla/5.0 (compatible; Google-InspectionTool/1.0)",
			want: "google-inspectiontool",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bot := v.findBotByUA(tt.ua)
			if bot == nil {
				t.Fatalf("no bot matches %q", tt.ua)
			}
			if bot.Name != tt.want {
				t.Errorf("%q matches %q, want %q", tt.ua, bot.Name, tt.want)
			}
		})
	}
}

// TestFindBotByUAIsDeterministic checks that the same User-Agent always
// resolves to the same bot.
func TestFindBotByUAIsDeterministic(t *testing.T) {
	v := newRegistryValidator(t)

	ua := "Mozilla/5.0 (compatible; AdsBot-Google-Mobile; +http://www.google.com/mobile/adsbot.html)"

	first := v.findBotByUA(ua)
	if first == nil {
		t.Fatalf("no bot matches %q", ua)
	}

	for i := 0; i < 1000; i++ {
		bot := v.findBotByUA(ua)
		if bot == nil {
			t.Fatalf("no bot matches %q on run %d", ua, i)
		}
		if bot.Name != first.Name {
			t.Fatalf("run %d matches %q, want %q", i, bot.Name, first.Name)
		}
	}
}

// TestFindBotByUAKeepsTheMarkerRules checks that the matching stays
// case-sensitive and bound to the word boundaries.
func TestFindBotByUAKeepsTheMarkerRules(t *testing.T) {
	v := newRegistryValidator(t)

	tests := []struct {
		name string
		ua   string
		want bool
	}{
		{"the wrong case does not match", "Mozilla/5.0 (compatible; googlebot/2.1)", false},
		{"a longer word does not match", "MyGooglebot/1.0", false},
		{"a marker with a suffix does not match", "GooglebotPro/1.0", false},
		{"the empty User-Agent matches nothing", "", false},
		{"the official marker matches", "Mozilla/5.0 (compatible; Googlebot/2.1)", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bot := v.findBotByUA(tt.ua)
			if (bot != nil) != tt.want {
				t.Errorf("findBotByUA(%q) matched %v, want %v", tt.ua, bot != nil, tt.want)
			}
		})
	}
}

// TestFindBotByUATieBreaksByName checks that two markers of the same length
// are decided by the lexicographically smallest name, regardless of the order
// of the registry.
func TestFindBotByUATieBreaksByName(t *testing.T) {
	orders := [][]*Bot{
		{
			{Name: "zbot", UA: "Alpha"},
			{Name: "abot", UA: "Bravo"},
		},
		{
			{Name: "abot", UA: "Bravo"},
			{Name: "zbot", UA: "Alpha"},
		},
	}

	for i, bots := range orders {
		v := &Validator{}
		v.setBots(bots)

		bot := v.findBotByUA("Alpha-Bravo")
		if bot == nil {
			t.Fatalf("order %d: no bot matches Alpha-Bravo", i)
		}
		if bot.Name != "abot" {
			t.Errorf("order %d: Alpha-Bravo matches %q, want the smallest name abot", i, bot.Name)
		}
	}
}

// TestContainsWordTreatsHyphenAsBoundary checks the boundary rule of the
// marker matching.
func TestContainsWordTreatsHyphenAsBoundary(t *testing.T) {
	if !containsWord("AdsBot-Google-Mobile", "AdsBot") {
		t.Error("the hyphen is a boundary: the word AdsBot is in AdsBot-Google-Mobile")
	}
	if containsWord("MyGooglebot/1.0", "Googlebot") {
		t.Error("an alphanumeric character is no boundary: MyGooglebot holds no word Googlebot")
	}
}

// TestLoadOrdersTheRegistryByName checks that the registry is ordered, so that
// the match of a User-Agent does not depend on the order of the files.
func TestLoadOrdersTheRegistryByName(t *testing.T) {
	bots, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("failed to load the registry: %v", err)
	}

	if len(bots) != registrySize {
		t.Errorf("the registry holds %d bots, want %d", len(bots), registrySize)
	}

	for i := 1; i < len(bots); i++ {
		if bots[i-1].Name >= bots[i].Name {
			t.Fatalf("the registry is not ordered: %q comes before %q", bots[i-1].Name, bots[i].Name)
		}
	}
}
