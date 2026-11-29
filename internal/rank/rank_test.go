package rank

import (
	"testing"

	"findbooks/internal/index"
)

func titles(hits []index.Hit) (out []string) {
	for _, h := range hits {
		out = append(out, h.Title)
	}
	return out
}

func TestHits(t *testing.T) {
	hits := []index.Hit{{Title: "Инопланетный гость"}, {Title: "Чужие дети солнца и луны"}, {Title: "Бездна"}, {Title: "Чужие дети"}}
	got := titles(Hits("чужие дети", hits))
	want := []string{"Чужие дети", "Чужие дети солнца и луны", "Инопланетный гость", "Бездна"}
	for i := range want {
		if i >= len(got) || got[i] != want[i] {
			t.Fatalf("Hits = %q, want %q", got, want)
		}
	}
	if got := titles(Hits("  ", hits)); len(got) != 4 || got[0] != hits[0].Title {
		t.Fatalf("empty query reordered: %q", got)
	}
}
