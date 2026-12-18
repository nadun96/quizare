package quiz

import (
	"fmt"
	"strings"

	"github.com/nadun96/quizplatform/internal/ask"
)

// The other 13 question types of polls (D-181). A quiz question of one of
// them keeps its options, key and answers in the poll's own shape, under
// "input", so both use the same inputs, checks and scoring.
const (
	ShortText Type = "SHORT_TEXT"
	Code      Type = "CODE"
	Number    Type = "NUMBER"
	Slider    Type = "SLIDER"
	Date      Type = "DATE"
	Time      Type = "TIME"
	Rating    Type = "RATING"
	Likert    Type = "LIKERT"
	Matrix    Type = "MATRIX"
	WordCloud Type = "WORD_CLOUD"
	File      Type = "FILE"
	Audio     Type = "AUDIO"
	Video     Type = "VIDEO"
)

// IsInput reports whether t is one of the types shared with polls.
func (t Type) IsInput() bool {
	switch t {
	case ShortText, Code, Number, Slider, Date, Time, Rating, Likert, Matrix, WordCloud, File, Audio, Video:
		return true
	}
	return false
}

// IsMedia reports whether the answer is an uploaded or recorded file.
func (t Type) IsMedia() bool { return t == File || t == Audio || t == Video }

// IsOpinion reports whether t has no right answer: any answer earns the marks.
func (t Type) IsOpinion() bool {
	return t == Rating || t == Likert || t == Matrix || t == WordCloud
}

// Ask is the question in the shape shared with polls, for an input type.
func (q Question) Ask() ask.Question {
	a := ask.Question{ID: q.ID, Type: ask.Type(q.Type), Text: q.Text}
	if q.Body.Input != nil {
		a.Body = *q.Body.Input
	}
	return a
}

// Ask is the same for what the student sees.
func (q StudentQuestion) Ask() ask.Question {
	return Question{ID: q.ID, Type: q.Type, Text: q.Text, Body: q.Body}.Ask()
}

func (q *Question) normaliseInput() {
	if !q.Type.IsInput() {
		q.Body.Input, q.Key.Input = nil, nil
		if q.Type == Essay {
			q.Key.Any = false
		}
		return
	}
	a := q.Ask()
	a.Normalise()
	a.Body.Format = "" // the question's own format says how its text reads
	q.Body = Body{Format: q.Body.Format, Input: &a.Body}
	if q.Type.IsOpinion() {
		q.Key.Any = true
	}
	if !q.Type.KeyAllowed() {
		q.Key.Any = false
	}
	if q.Key.Any || !a.Type.Scorable() {
		q.Key.Input = nil
	}
}

func (q Question) checkInput(needKey bool, f map[string]string) {
	if q.Body.Input == nil {
		f["body.input"] = "this question type needs its options"
		return
	}
	a := q.Ask()
	for k, v := range a.Validate() {
		if k != "text" { // checked with the quiz's own limits
			f[k] = v
		}
	}
	if !a.Type.Scorable() {
		return
	}
	if q.Key.Input == nil {
		if needKey && !q.Key.Any {
			f["key"] = "give the right answer, or choose another way of marking"
		}
		return
	}
	for k, v := range a.ValidateKey(q.Key.Input) {
		f[k] = v
	}
}

// checkInputResponse checks an answer of an input type and tidies it in
// place. A file answer is only checked for its shape here: whoever saves it
// knows the upload it points to.
func checkInputResponse(q Question, r Response) error {
	if r.Input == nil || r.Input.Empty() {
		return nil
	}
	if q.Type.IsMedia() {
		if r.Input.File == nil || strings.TrimSpace(r.Input.File.ID) == "" {
			return fmt.Errorf("upload the file instead")
		}
		*r.Input = ask.Answer{File: r.Input.File}
		return nil
	}
	_, err := q.Ask().CheckAnswer(r.Input)
	return err
}
