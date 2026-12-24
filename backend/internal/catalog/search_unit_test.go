package catalog

import (
	"strings"
	"testing"
)

func TestNormalizeQuery(t *testing.T) {
	cases := map[string]string{
		"  elden    ring ":       "elden ring",
		"":                       "",
		"\tzelda\n":              "zelda",
		strings.Repeat("a", 150): strings.Repeat("a", 100),
	}
	for in, want := range cases {
		if got := normalizeQuery(in); got != want {
			t.Errorf("normalizeQuery(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEscapeLike(t *testing.T) {
	if got := escapeLike(`50%_off\`); got != `50\%\_off\\` {
		t.Errorf("escapeLike = %q", got)
	}
}

func TestParseList(t *testing.T) {
	got, ok := parseList("PC, xbox,pc,", platformLabels)
	if !ok || len(got) != 2 || got[0] != "pc" || got[1] != "xbox" {
		t.Errorf("parseList = %v, %v", got, ok)
	}
	if _, ok := parseList("pc,ps9", platformLabels); ok {
		t.Error("parseList accepted an unknown platform")
	}
}

func TestSearchClauseParamsAllInCondition(t *testing.T) {
	// Regression test: the count query uses cond without relevance, so every
	// parameter must appear in cond or Postgres fails with "could not
	// determine data type of parameter".
	for _, q := range []string{"ze", "witcher"} {
		b := &queryBuilder{}
		cond, _ := searchClause(b, q)
		for i := range b.args {
			if !strings.Contains(cond, "$"+string(rune('1'+i))) {
				t.Errorf("q=%q: parameter $%d not used in cond %q", q, i+1, cond)
			}
		}
	}
}
