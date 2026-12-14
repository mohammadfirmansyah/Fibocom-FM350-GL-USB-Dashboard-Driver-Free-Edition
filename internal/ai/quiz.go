package ai

// The word quiz of the glossary: a few quick questions about the terms of a
// page or a chapter (web/static/quiz.js). A word answered right counts as
// learned, exactly like one opened in Smart AI.

import (
	"strings"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// quizRounds is the number of questions of a whole quiz.
const quizRounds = 5

// QuizResult is what a quiz changed.
type QuizResult struct {
	Right    int      `json:"right"`
	Total    int      `json:"total"`
	New      int      `json:"new"`     // words learned by this quiz
	Learned  int      `json:"learned"` // words learned so far …
	Terms    int      `json:"terms"`   // … of the whole glossary
	Progress Progress `json:"progress"`
}

// FinishQuiz records a quiz: the words answered right and the number of
// questions answered (fewer than quizRounds when it was left early).
func (a *Assistant) FinishQuiz(right []string, total int) (QuizResult, error) {
	res := QuizResult{Total: total}
	var nodes []string
	seen := map[string]bool{}
	for _, id := range right {
		i := glossaryIndex(id)
		if i < 0 || seen[id] {
			return res, i18n.Err("invalid quiz result", "hasil kuis tidak valid")
		}
		seen[id] = true
		nodes = append(nodes, glossaryNode(&glossary[i]))
	}
	if total < 1 || total > quizRounds || len(nodes) > total {
		return res, i18n.Err("invalid quiz result", "hasil kuis tidak valid")
	}
	res.Right, res.New = len(nodes), a.prog.learn(nodes)
	res.Learned, res.Terms = a.glossaryLearned("")
	res.Progress = a.progressView()
	go func() { // medals are written to disk: the answer does not wait
		a.e.AchieveAI(a.prog.discovered(), TotalQuestions(), false)
		a.e.AchieveGlossary(a.glossaryCount())
		if total == quizRounds {
			a.e.AchieveQuiz(res.Right == total)
		}
	}()
	return res, nil
}

// glossaryIndex is the position of a term, or -1.
func glossaryIndex(id string) int {
	for i := range glossary {
		if glossary[i].ID == id {
			return i
		}
	}
	return -1
}

// quizOption offers the quiz under the glossary menus and terms.
func quizOption(nodeID string) (Option, bool) {
	if nodeID != "gloss" && !strings.HasPrefix(nodeID, "gloss.") {
		return Option{}, false
	}
	cat := ""
	if p := strings.Split(nodeID, "."); len(p) > 1 {
		cat = p[1]
	}
	return Option{ID: "quiz:" + cat, Label: S("Play the word quiz", "Main kuis kata"), Icon: "🎯", Kind: "quiz"}, true
}
