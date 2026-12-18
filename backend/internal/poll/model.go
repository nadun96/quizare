// Package poll runs live polls (D-40): anonymous or identified participants,
// every question input type, and results aggregated as answers arrive.
package poll

import "github.com/nadun96/quizplatform/internal/ask"

// The question model is shared with quizzes (D-181); polls keep its names.
type (
	Type     = ask.Type
	Choice   = ask.Choice
	Body     = ask.Body
	Question = ask.Question
	Key      = ask.Key
	Answer   = ask.Answer
	FileRef  = ask.FileRef
)

const (
	Single    = ask.Single
	Multi     = ask.Multi
	Match     = ask.Match
	BlankOpt  = ask.BlankOpt
	BlankText = ask.BlankText
	Drag      = ask.Drag
	Essay     = ask.Essay
	ShortText = ask.ShortText
	WordCloud = ask.WordCloud
	Number    = ask.Number
	Date      = ask.Date
	Time      = ask.Time
	Rating    = ask.Rating
	Slider    = ask.Slider
	Likert    = ask.Likert
	Matrix    = ask.Matrix
	File      = ask.File
	Audio     = ask.Audio
	Video     = ask.Video
	Code      = ask.Code
)

const (
	PollStorageLimit = 200 << 20 // per poll, all files together
	MaxParticipants  = 2000
	MaxQuestions     = 50
	// JoinBurst joins can arrive at once from one network address, then four a
	// second. A whole lecture hall behind one school router joins together
	// (D-51); the limit still slows a script filling a poll with fake people.
	JoinBurst = 150

	DefaultPoints = ask.DefaultPoints
	MaxPoints     = ask.MaxPoints
	MaxFileMB     = ask.MaxFileMB
	AudioMaxBytes = ask.AudioMaxBytes
	VideoMaxBytes = ask.VideoMaxBytes
)

var (
	AllTypes      = ask.AllTypes
	DefaultLikert = ask.DefaultLikert
	NormaliseWord = ask.NormaliseWord
	Fraction      = ask.Fraction
	Points        = ask.Points
)
