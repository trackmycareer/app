package weeklyprompt

import "time"

// questionPool is fixed and static. The frontend mirrors it in
// src/lib/weeklyPromptQuestions.ts; keep the two in step.
var questionPool = []Question{
	{Text: "Did someone thank you?", Category: "positive_feedback"},
	{Text: "What did you ship?", Category: "shipped_feature"},
	{Text: "Did you fix a process?", Category: "process_improvement"},
	{Text: "Did you help someone get unstuck?", Category: "leadership_moment"},
	{Text: "Did you save time or money?", Category: "cost_saving"},
	{Text: "What did you finish?", Category: "project"},
}

// questionsForWeek returns three consecutive questions, rotating each ISO
// week, so the email and the dashboard card agree for a given week.
func questionsForWeek(weekStart time.Time) []Question {
	_, week := weekStart.ISOWeek()
	start := (week * 3) % len(questionPool)
	out := make([]Question, 3)
	for i := range out {
		out[i] = questionPool[(start+i)%len(questionPool)]
	}
	return out
}
