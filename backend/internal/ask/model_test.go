package ask

import (
	"strings"
	"testing"
)

func ptr[T any](v T) *T { return &v }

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

// One valid question per type, with an accepted and a rejected answer each.
func cases() []struct {
	q       Question
	ok, bad Answer
} {
	return []struct {
		q       Question
		ok, bad Answer
	}{
		{q(Single, "Pick", Body{Options: opts("a", "b")}), Answer{Selected: []string{"o1"}}, Answer{Selected: []string{"o1", "o2"}}},
		{q(Multi, "Pick", Body{Options: opts("a", "b", "c"), MaxChoices: 2}), Answer{Selected: []string{"o1", "o3"}}, Answer{Selected: []string{"o1", "o2", "o3"}}},
		{q(Match, "Match", Body{Left: opts("x", "y"), Right: opts("1", "2")}), Answer{Pairs: map[string]string{"l1": "r2"}}, Answer{Pairs: map[string]string{"l1": "r9"}}},
		{q(BlankOpt, "The [[1]] sky", Body{Options: opts("blue", "red")}), Answer{Blanks: map[string]string{"1": "o1"}}, Answer{Blanks: map[string]string{"1": "o7"}}},
		{q(BlankText, "Water is [[1]]", Body{}), Answer{Blanks: map[string]string{"1": "wet"}}, Answer{Blanks: map[string]string{"2": "x"}}},
		{q(Drag, "Rank", Body{Options: opts("a", "b", "c")}), Answer{Order: []string{"o3", "o1", "o2"}}, Answer{Order: []string{"o1", "o1", "o2"}}},
		{q(Drag, "Sort", Body{Options: opts("a", "b"), Zones: opts("X", "Y")}), Answer{Pairs: map[string]string{"o1": "z2"}}, Answer{Pairs: map[string]string{"o1": "z3"}}},
		{q(Essay, "Why", Body{MaxWords: 3}), Answer{Text: ptr("one two three")}, Answer{Text: ptr("one two three four")}},
		{q(ShortText, "Name", Body{MaxLength: 5}), Answer{Text: ptr("hello")}, Answer{Text: ptr("hello world")}},
		{q(WordCloud, "Words", Body{MaxEntries: 2}), Answer{Words: []string{"Fun!", "fast"}}, Answer{Words: []string{"a", "b", "c"}}},
		{q(Number, "Age", Body{Min: ptr(0.0), Max: ptr(120.0), Step: ptr(1.0)}), Answer{Number: ptr(17.0)}, Answer{Number: ptr(17.5)}},
		{q(Date, "When", Body{From: "2026-01-01", To: "2026-12-31"}), Answer{Date: "2026-10-05"}, Answer{Date: "2027-01-01"}},
		{q(Time, "When", Body{From: "08:00", To: "17:00"}), Answer{Time: "09:30"}, Answer{Time: "25:00"}},
		{q(Rating, "Rate", Body{Points: 5}), Answer{Number: ptr(4.0)}, Answer{Number: ptr(6.0)}},
		{q(Slider, "How much", Body{Min: ptr(0.0), Max: ptr(10.0), Step: ptr(0.5)}), Answer{Number: ptr(7.5)}, Answer{Number: ptr(7.3)}},
		{q(Likert, "Agree?", Body{Rows: opts("Fun", "Useful")}), Answer{Rows: map[string]string{"row1": "5", "row2": "1"}}, Answer{Rows: map[string]string{"row1": "6"}}},
		{q(Matrix, "Grid", Body{Rows: opts("A", "B"), Columns: opts("Yes", "No")}), Answer{Rows: map[string]string{"row1": "col2"}}, Answer{Rows: map[string]string{"row9": "col1"}}},
		{q(Matrix, "Grid", Body{Rows: opts("A"), Columns: opts("x", "y"), Mode: "multi"}), Answer{Multi: map[string][]string{"row1": {"col1", "col2"}}}, Answer{Multi: map[string][]string{"row1": {"col1", "col1"}}}},
		{q(Matrix, "Grid", Body{Rows: opts("A"), Columns: opts("x", "y"), Mode: "text"}), Answer{Cells: map[string]string{"row1|col2": "hi"}}, Answer{Cells: map[string]string{"row1col2": "hi"}}},
		{q(Code, "Write a loop", Body{Language: "Go"}), Answer{Text: ptr("for {}\n\tbreak")}, Answer{Text: ptr(strings.Repeat("x", 10001))}},
	}
}

func TestEveryTypeValidatesQuestionsAndAnswers(t *testing.T) {
	seen := map[Type]bool{}
	for _, c := range cases() {
		seen[c.q.Type] = true
		if f := c.q.Validate(); len(f) > 0 {
			t.Fatalf("%s: valid question rejected: %v", c.q.Type, f)
		}
		ok := c.ok
		if empty, err := c.q.CheckAnswer(&ok); err != nil || empty {
			t.Errorf("%s: good answer rejected (empty=%v): %v", c.q.Type, empty, err)
		}
		bad := c.bad
		if _, err := c.q.CheckAnswer(&bad); err == nil {
			t.Errorf("%s: bad answer accepted: %+v", c.q.Type, c.bad)
		}
		if empty, err := c.q.CheckAnswer(&Answer{}); !empty || err != nil {
			t.Errorf("%s: an empty answer should clear (empty=%v, err=%v)", c.q.Type, empty, err)
		}
	}
	for _, typ := range AllTypes {
		if !seen[typ] && !typ.IsMedia() {
			t.Errorf("no test case for %s", typ)
		}
	}
}

func TestAnswersKeepOnlyTheirFields(t *testing.T) {
	x := q(Single, "Pick", Body{Options: opts("a", "b")})
	a := Answer{Selected: []string{"o2"}, Text: ptr("sneaky"), Words: []string{"x"}}
	if _, err := x.CheckAnswer(&a); err != nil {
		t.Fatal(err)
	}
	if a.Text != nil || a.Words != nil {
		t.Fatalf("extra fields kept: %+v", a)
	}
	wc := q(WordCloud, "Words", Body{MaxEntries: 3})
	w := Answer{Words: []string{"  Hello,  World! ", "hello world", "?"}}
	if _, err := wc.CheckAnswer(&w); err != nil {
		t.Fatal(err)
	}
	if strings.Join(w.Words, "|") != "hello world" {
		t.Fatalf("words not normalised and de-duplicated: %q", w.Words)
	}
	// Media answers are set only by the upload endpoint.
	f := q(File, "Upload", Body{})
	if _, err := f.CheckAnswer(&Answer{File: &FileRef{ID: "x"}}); err == nil {
		t.Fatal("a JSON file reference was accepted")
	}
}

func TestQuestionValidation(t *testing.T) {
	for name, c := range map[string]Question{
		"unknown type":       q("POLL", "x", Body{}),
		"one option":         q(Single, "x", Body{Options: opts("a")}),
		"blank without mark": q(BlankText, "no blanks", Body{}),
		"likert 4 points":    q(Likert, "x", Body{Rows: opts("a"), Scale: []string{"1", "2", "3", "4"}}),
		"rating 11":          q(Rating, "x", Body{Points: 11}),
		"slider min>=max":    q(Slider, "x", Body{Min: ptr(5.0), Max: ptr(5.0)}),
		"bad date":           q(Date, "x", Body{From: "05/10/2026"}),
		"matrix mode":        q(Matrix, "x", Body{Rows: opts("a"), Columns: opts("b", "c"), Mode: "stars"}),
		"file 6 MB":          q(File, "x", Body{MaxMB: 6}),
		"video 60 s":         q(Video, "x", Body{MaxSeconds: 60}),
		"accept exe":         q(File, "x", Body{Accept: []string{"exe"}}),
		"empty text":         q(ShortText, "  ", Body{}),
	} {
		if len(c.Validate()) == 0 {
			t.Errorf("%s: accepted", name)
		}
	}
	// Defaults fill in what a teacher leaves out.
	l := q(Likert, "x", Body{Rows: opts("a")})
	if len(l.Body.Scale) != 5 || l.Body.Scale[4] != "Strongly agree" {
		t.Fatalf("default Likert scale: %v", l.Body.Scale)
	}
	if s := q(Slider, "x", Body{}); *s.Body.Min != 0 || *s.Body.Max != 100 {
		t.Fatal("slider defaults")
	}
}

func TestAllowedFile(t *testing.T) {
	img := q(File, "x", Body{Accept: []string{"image"}})
	if _, ok := AllowedFile(img, "a.png", "image/png", "image/png"); !ok {
		t.Fatal("png rejected")
	}
	if _, ok := AllowedFile(img, "a.png", "text/html; charset=utf-8", "image/png"); ok {
		t.Fatal("HTML disguised as PNG accepted")
	}
	doc := q(File, "x", Body{Accept: []string{"document"}})
	if ct, ok := AllowedFile(doc, "Report.DOCX", "application/zip", ""); !ok || !strings.Contains(ct, "officedocument") {
		t.Fatalf("docx: %q %v", ct, ok)
	}
	if _, ok := AllowedFile(doc, "evil.zip", "application/zip", ""); ok {
		t.Fatal("plain zip accepted as a document")
	}
	audio := q(Audio, "x", Body{})
	if ct, ok := AllowedFile(audio, "r.webm", "video/webm", "audio/webm;codecs=opus"); !ok || ct != "audio/webm" {
		t.Fatalf("recorded audio: %q %v", ct, ok)
	}
	video := q(Video, "x", Body{})
	if _, ok := AllowedFile(video, "x.mp4", "audio/mpeg", "video/mp4"); ok {
		t.Fatal("mp3 accepted as video")
	}
	if CleanName(`..\..\secret".txt`) != "secret.txt" {
		t.Fatalf("clean name: %q", CleanName(`..\..\secret".txt`))
	}
}
