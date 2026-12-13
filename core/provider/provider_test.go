package provider

import "testing"

func TestPickFast(t *testing.T) {
	models := []Model{
		{ID: "big-sol", Name: "Big Sol", Description: "Most capable model for complex work.", Image: true},
		{ID: "small-luna", Name: "Small Luna", Description: "Fast and affordable model for easier tasks.", Image: true},
	}
	if got := PickFast(models, false).ID; got != "small-luna" {
		t.Errorf("PickFast = %s", got)
	}
	claude := []Model{{ID: "default", Name: "claude-big"}, {ID: "sonnet", Name: "Sonnet", Description: "Efficient for routine tasks"},
		{ID: "haiku", Name: "Haiku", Description: "Fastest for quick answers"}}
	if got := PickFast(claude, false).ID; got != "haiku" {
		t.Errorf("PickFast claude = %s", got)
	}
	if got := LowestEffort([]Effort{{"high", "High"}, {"Low", "low"}}); got != "Low" {
		t.Errorf("LowestEffort = %s", got)
	}
}

func TestDirective(t *testing.T) {
	for text, want := range map[string]bool{"[[AÇ 3]]": true, " [[aç 3, 7]]\n": true, "[[AC 1]]": true,
		"[[AÇ 3]] ve dahası": false, "Cevap": false, "[[AÇ ]]": true} {
		if Directive.MatchString(text) != want {
			t.Errorf("Directive(%q) != %v", text, want)
		}
	}
}

func TestASCIIJSON(t *testing.T) {
	if got := asciiJSON(`a"ğ😀`); got != `"a\"\u011f\ud83d\ude00"` {
		t.Errorf("asciiJSON = %q", got)
	}
}
