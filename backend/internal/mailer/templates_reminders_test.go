package mailer

import (
	"strings"
	"testing"
	"time"
)

func sampleWeeklyPrompt() WeeklyPromptData {
	return WeeklyPromptData{
		Questions: []PromptLink{
			{Text: "Did someone thank you?", URL: "https://app.example/wins?category=positive_feedback&new=1"},
			{Text: "What did you ship?", URL: "https://app.example/wins?category=shipped_feature&new=1"},
			{Text: "Did you fix a process?", URL: "https://app.example/wins?category=process_improvement&new=1"},
		},
		ShowWeeks:   true,
		WeeksLogged: 5,
		Weeks:       [8]bool{true, true, false, true, true, false, true, false},
		ComingUp: []ComingUpItem{
			{Text: "Your January review at Ledgerline is in 4 weeks, on 1 January 2027.", LinkText: "Start your review packet", URL: "https://app.example/packets/new?basis=previous_review&from=2026-07-01"},
			{Text: "AWS Solutions Architect Associate expires on 28 December 2026, in 24 days.", LinkText: "Review certification", URL: "https://app.example/certifications/1/edit"},
		},
		ScheduleLine:       "Fridays at 15:00, Europe/London",
		SettingsURL:        "https://app.example/profile#reminders",
		UnsubscribePageURL: "https://app.example/unsubscribe/tok",
		OneClickURL:        "https://api.example/api/v1/email-actions/tok/unsubscribe",
	}
}

// The text part must keep raw ampersands; html/template would write &amp;.
func TestWeeklyPromptTextKeepsRawURLs(t *testing.T) {
	view := newWeeklyPromptView("Sam", sampleWeeklyPrompt())
	text, err := renderText(weeklyPromptTextTmpl, view)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	for _, want := range []string{
		"Hi Sam.",
		"https://app.example/wins?category=positive_feedback&new=1",
		"you logged wins in 5 of the last 8 weeks",
		"Coming up",
		"Start your review packet: https://app.example/packets/new?basis=previous_review&from=2026-07-01",
		"Fridays at 15:00, Europe/London",
		"Turn off the weekly prompt: https://app.example/unsubscribe/tok",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("text part missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "&amp;") {
		t.Error("text part contains an HTML escaped ampersand")
	}
	if strings.Contains(text, "—") {
		t.Error("text part contains an em dash")
	}
}

func TestWeeklyPromptOptionalBlocks(t *testing.T) {
	d := sampleWeeklyPrompt()
	d.ShowWeeks = false
	d.ComingUp = nil
	view := newWeeklyPromptView("Sam", d)

	text, err := renderText(weeklyPromptTextTmpl, view)
	if err != nil {
		t.Fatalf("render text: %v", err)
	}
	html, err := renderTemplate(weeklyPromptHTMLTmpl, view)
	if err != nil {
		t.Fatalf("render html: %v", err)
	}
	for _, body := range []string{text, html} {
		if strings.Contains(body, "of the last 8 weeks") {
			t.Error("weeks sentence shown for a user with no wins")
		}
		if strings.Contains(body, "Coming up") {
			t.Error("empty Coming up block shown")
		}
	}
}

func TestWeeklyPromptHTMLEscapesName(t *testing.T) {
	view := newWeeklyPromptView(`<script>alert(1)</script>`, sampleWeeklyPrompt())
	html, err := renderTemplate(weeklyPromptHTMLTmpl, view)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if strings.Contains(html, "<script>") {
		t.Fatal("name was not escaped in the HTML part")
	}
	if strings.Count(html, "<h1") != 1 {
		t.Error("the email must have exactly one h1")
	}
}

func TestPausedAndReviewTemplatesRender(t *testing.T) {
	paused := pausedView{Name: "Sam", WeeklyPromptPausedData: WeeklyPromptPausedData{
		ResumePageURL: "https://app.example/resume/tok",
		SettingsURL:   "https://app.example/profile#reminders",
	}}
	if _, err := renderTemplate(weeklyPromptPausedHTMLTmpl, paused); err != nil {
		t.Errorf("paused html: %v", err)
	}
	text, err := renderText(weeklyPromptPausedTextTmpl, paused)
	if err != nil {
		t.Errorf("paused text: %v", err)
	}
	if !strings.Contains(text, "https://app.example/resume/tok") {
		t.Error("paused text missing the resume link")
	}

	review := reviewView{Name: "Sam", ReviewReminderData: ReviewReminderData{
		Label: "January review", Company: "Ledgerline", JobTitle: "Senior Software Engineer",
		ReviewDate: "1 January 2027", Relative: "in 4 weeks",
		PacketURL:   "https://app.example/packets/new?a=1&b=2",
		SettingsURL: "https://app.example/profile#reminders",
		JobURL:      "https://app.example/jobs/x/edit#performance-reviews",
	}}
	if _, err := renderTemplate(reviewReminderHTMLTmpl, review); err != nil {
		t.Errorf("review html: %v", err)
	}
	text, err = renderText(reviewReminderTextTmpl, review)
	if err != nil {
		t.Errorf("review text: %v", err)
	}
	if !strings.Contains(text, "https://app.example/packets/new?a=1&b=2") {
		t.Error("review text part mangled the packet URL")
	}
}

func TestReviewReminderSubject(t *testing.T) {
	got := reviewReminderSubject(ReviewReminderData{Label: "January review", Company: "Ledgerline", Relative: "in 4 weeks"})
	if want := "Your January review at Ledgerline is in 4 weeks"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func headerBlock(msg []byte) string {
	s := string(msg)
	if i := strings.Index(s, "\r\n\r\n"); i >= 0 {
		return s[:i]
	}
	return s
}

func TestBuildMessageHeaders(t *testing.T) {
	now := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		subject  string
		extra    []header
		contains []string
		excludes []string
	}{
		{
			name:     "plain subject is still encoded safely",
			subject:  "Anything worth writing down this week?",
			contains: []string{"Subject: ", "Date: Fri, 04 Dec 2026 15:00:00 +0000", "Message-ID: <", "@trackmy.career>"},
		},
		{
			name:     "non ASCII subject is Q encoded",
			subject:  "Your review at Café Zoë is in 4 weeks",
			contains: []string{"Subject: =?utf-8?q?"},
			excludes: []string{"Café"},
		},
		{
			name:     "CRLF in subject cannot add a header",
			subject:  "Your review at Evil\r\nBcc: victim@example.com is in 4 weeks",
			excludes: []string{"\r\nBcc:"},
		},
		{
			name:    "list unsubscribe headers",
			subject: "Anything worth writing down this week?",
			extra:   listUnsubscribeHeaders("https://api.example/api/v1/email-actions/tok/unsubscribe"),
			contains: []string{
				"List-Unsubscribe: <https://api.example/api/v1/email-actions/tok/unsubscribe>",
				"List-Unsubscribe-Post: List-Unsubscribe=One-Click",
			},
		},
		{
			name:     "CRLF in an extra header value is stripped",
			subject:  "x",
			extra:    []header{{Name: "List-Unsubscribe", Value: "<https://a>\r\nBcc: victim@example.com"}},
			excludes: []string{"\r\nBcc:"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := buildMessage("trackmy.career <noreply@trackmy.career>", "sam@example.com", tt.subject, "<p>x</p>", "x", tt.extra, now)
			head := headerBlock(msg)
			for _, want := range tt.contains {
				if !strings.Contains(head, want) {
					t.Errorf("headers missing %q:\n%s", want, head)
				}
			}
			for _, bad := range tt.excludes {
				if strings.Contains(head, bad) {
					t.Errorf("headers contain %q:\n%s", bad, head)
				}
			}
		})
	}
}

func TestListUnsubscribeHeadersEmpty(t *testing.T) {
	if h := listUnsubscribeHeaders(""); h != nil {
		t.Errorf("want no headers without a one-click URL, got %v", h)
	}
}

func TestNewMessageIDFallsBackToDefaultDomain(t *testing.T) {
	id := newMessageID("not an address")
	if !strings.HasPrefix(id, "<") || !strings.HasSuffix(id, "@trackmy.career>") {
		t.Errorf("unexpected Message-ID %q", id)
	}
	first, second := newMessageID("a@b.example"), newMessageID("a@b.example")
	if first == second {
		t.Error("Message-IDs must be unique")
	}
}
