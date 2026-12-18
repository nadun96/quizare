package poll

import (
	"testing"
	"time"
)

func q(t Type, text string, b Body) Question {
	x := Question{ID: "q", Type: t, Text: text, Body: b}
	x.Normalise()
	return x
}

func opts(texts ...string) []Choice {
	cs := make([]Choice, len(texts))
	for i, t := range texts {
		cs[i] = Choice{Text: t}
	}
	return cs
}

func ptr[T any](v T) *T { return &v }

func entries(as ...Answer) []Entry {
	out := make([]Entry, len(as))
	for i, a := range as {
		out[i] = Entry{ParticipantID: string(rune('a' + i)), Value: a, At: time.Unix(int64(i), 0)}
	}
	return out
}

func TestAggregate(t *testing.T) {
	single := q(Single, "Pick", Body{Options: opts("a", "b")})
	r := Aggregate(single, entries(Answer{Selected: []string{"o1"}}, Answer{Selected: []string{"o1"}}, Answer{Selected: []string{"o2"}}), nil, false)
	if r.Responses != 3 || r.Counts["o1"] != 2 || r.Counts["o2"] != 1 {
		t.Fatalf("single: %+v", r)
	}

	wc := q(WordCloud, "Words", Body{})
	es := entries(Answer{Words: []string{"fun", "fast"}}, Answer{Words: []string{"fun"}}, Answer{Words: []string{"rude"}})
	es[2].Hidden = true
	pub := Aggregate(wc, es, map[string]bool{"fast": true}, false)
	if pub.Responses != 2 || len(pub.Words) != 1 || pub.Words[0] != (WordCount{Word: "fun", Count: 2}) {
		t.Fatalf("public cloud must drop hidden answers and words: %+v", pub.Words)
	}
	tv := Aggregate(wc, es, map[string]bool{"fast": true}, true)
	if len(tv.Words) != 2 || !tv.Words[1].Hidden {
		t.Fatalf("teacher cloud keeps hidden words flagged: %+v", tv.Words)
	}

	essay := q(Essay, "Why", Body{})
	es = entries(Answer{Text: ptr("first")}, Answer{Text: ptr("second")})
	es[0].Hidden, es[1].Name = true, "Amaya"
	pub = Aggregate(essay, es, nil, false)
	if len(pub.Texts) != 1 || pub.Texts[0].Text != "second" || pub.Texts[0].Name != "" || pub.Texts[0].ParticipantID != "" {
		t.Fatalf("public texts: %+v", pub.Texts)
	}
	tv = Aggregate(essay, es, nil, true)
	if len(tv.Texts) != 2 || tv.Texts[0].Name != "Amaya" || !tv.Texts[1].Hidden {
		t.Fatalf("teacher texts, newest first with names: %+v", tv.Texts)
	}

	rating := q(Rating, "Rate", Body{Points: 5})
	r = Aggregate(rating, entries(Answer{Number: ptr(5.0)}, Answer{Number: ptr(4.0)}, Answer{Number: ptr(5.0)}), nil, false)
	if r.Stats.Mean != 4.67 || r.Stats.Median != 5 || len(r.Stats.Buckets) != 5 || r.Stats.Buckets[4].Count != 2 {
		t.Fatalf("rating stats: %+v", r.Stats)
	}
	num := q(Number, "Guess", Body{})
	r = Aggregate(num, entries(Answer{Number: ptr(1.0)}, Answer{Number: ptr(1000.0)}, Answer{Number: ptr(500.5)}), nil, false)
	total := 0
	for _, b := range r.Stats.Buckets {
		total += b.Count
	}
	if len(r.Stats.Buckets) != 10 || total != 3 {
		t.Fatalf("number buckets: %+v", r.Stats.Buckets)
	}

	rank := q(Drag, "Rank", Body{Options: opts("a", "b", "c")})
	r = Aggregate(rank, entries(Answer{Order: []string{"o2", "o1", "o3"}}, Answer{Order: []string{"o2", "o3", "o1"}}), nil, false)
	if r.Ranks[0].ID != "o2" || r.Ranks[0].AvgRank != 1 || r.Ranks[0].First != 2 {
		t.Fatalf("ranking: %+v", r.Ranks)
	}

	lik := q(Likert, "Agree?", Body{Rows: opts("Fun")})
	r = Aggregate(lik, entries(Answer{Rows: map[string]string{"row1": "5"}}, Answer{Rows: map[string]string{"row1": "4"}}), nil, false)
	if r.Grid["row1"]["5"] != 1 || r.RowMeans["row1"] != 4.5 {
		t.Fatalf("likert: %+v", r)
	}

	date := q(Date, "When", Body{})
	r = Aggregate(date, entries(Answer{Date: "2026-10-06"}, Answer{Date: "2026-10-05"}, Answer{Date: "2026-10-06"}), nil, false)
	if len(r.Values) != 2 || r.Values[0].Value != "2026-10-05" || r.Values[1].Count != 2 {
		t.Fatalf("dates in order: %+v", r.Values)
	}

	file := q(Audio, "Say hi", Body{})
	es = entries(Answer{File: &FileRef{ID: "f1", Name: "a.webm"}})
	if Aggregate(file, es, nil, false).Files != nil {
		t.Fatal("participants must never see the file list")
	}
	if len(Aggregate(file, es, nil, true).Files) != 1 {
		t.Fatal("teacher sees files")
	}
}

func TestSafeCSV(t *testing.T) {
	for in, want := range map[string]string{"=SUM(A1)": "'=SUM(A1)", "+1": "'+1", "@x": "'@x", "fine": "fine", "": ""} {
		if got := safeCSV(in); got != want {
			t.Errorf("safeCSV(%q) = %q", in, got)
		}
	}
}

func TestCombineGroupScores(t *testing.T) {
	cases := []struct {
		acc, calc string
		scores    []float64
		members   int
		want      float64
	}{
		{"all", "sum", []float64{100, 50}, 3, 150},
		{"all", "average", []float64{100, 50}, 3, 50}, // the silent member counts as 0
		{"all", "average", []float64{100, 50}, 2, 75},
		{"all", "max", []float64{20, 80}, 3, 80},
		{"all", "min", []float64{20, 80}, 3, 0}, // not everyone answered
		{"all", "min", []float64{20, 80}, 2, 20},
		{"best", "sum", []float64{20, 80}, 2, 80},
		{"first", "sum", []float64{20, 80}, 2, 20},
		{"captain", "average", []float64{70}, 4, 70},
		{"all", "sum", nil, 4, 0},
		{"all", "average", []float64{100, 0, 0}, 3, 33.33},
	}
	for _, c := range cases {
		if got := combine(c.acc, c.calc, c.scores, c.members); got != c.want {
			t.Errorf("%s/%s %v of %d: got %g, want %g", c.acc, c.calc, c.scores, c.members, got, c.want)
		}
	}
}
