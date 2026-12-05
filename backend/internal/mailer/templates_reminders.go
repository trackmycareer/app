package mailer

import (
	"bytes"
	"fmt"
	"html/template"
	"log/slog"
	texttemplate "text/template"
)

// Plain text parts in this file use text/template. html/template would escape
// "&" in URLs to "&amp;", which breaks links in a text/plain part. The text
// parts are only ever sent as text/plain, never served as HTML.

const (
	weeklyPromptSubject       = "Anything worth writing down this week?"
	weeklyPromptPausedSubject = "We have paused your weekly prompt"
)

// PromptLink is one question in the weekly prompt, linking to quick add with
// the matching category.
type PromptLink struct {
	Text string
	URL  string
}

// ComingUpItem is a short line about something due soon. LinkText and URL are
// optional.
type ComingUpItem struct {
	Text     string
	LinkText string
	URL      string
}

// WeeklyPromptData holds everything the weekly prompt email shows. URLs are
// absolute. OneClickURL is the RFC 8058 endpoint on the API; when it is empty
// the List-Unsubscribe headers are left out.
type WeeklyPromptData struct {
	Questions          []PromptLink
	ShowWeeks          bool
	WeeksLogged        int
	Weeks              [8]bool
	ComingUp           []ComingUpItem
	ScheduleLine       string
	SettingsURL        string
	UnsubscribePageURL string
	OneClickURL        string
}

// WeeklyPromptPausedData holds the links in the auto pause email.
type WeeklyPromptPausedData struct {
	ResumePageURL string
	SettingsURL   string
}

// ReviewReminderData holds the review reminder email fields. ReviewDate is
// preformatted ("1 January 2027") and Relative reads "in 4 weeks".
type ReviewReminderData struct {
	Label       string
	Company     string
	JobTitle    string
	ReviewDate  string
	Relative    string
	PacketURL   string
	SettingsURL string
	JobURL      string
}

// reviewReminderSubject reads "Your January review at Ledgerline is in 4 weeks".
func reviewReminderSubject(d ReviewReminderData) string {
	return fmt.Sprintf("Your %s at %s is %s", d.Label, d.Company, d.Relative)
}

type weeklyPromptView struct {
	Name string
	WeeklyPromptData
	WeekCells []weekCell
}

type weekCell struct {
	Logged  bool
	Current bool
}

type pausedView struct {
	Name string
	WeeklyPromptPausedData
}

type reviewView struct {
	Name string
	ReviewReminderData
}

func newWeeklyPromptView(name string, d WeeklyPromptData) weeklyPromptView {
	cells := make([]weekCell, len(d.Weeks))
	for i, logged := range d.Weeks {
		cells[i] = weekCell{Logged: logged, Current: i == len(d.Weeks)-1}
	}
	return weeklyPromptView{Name: name, WeeklyPromptData: d, WeekCells: cells}
}

func renderText[T any](tmpl *texttemplate.Template, data T) (string, error) {
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// smallFooter closes the card with a footer line and the copyright row. The
// footer content is a template so it can hold links.
func smallFooter(content string) string {
	return htmlCardClose + `
          <tr>
            <td style="padding:24px 40px 32px;">
              <table role="presentation" width="100%" cellpadding="0" cellspacing="0">
                <tr>
                  <td style="border-top:1px solid #ede7df;padding-top:20px;">
                    <p style="margin:0;color:#78716c;font-size:12px;line-height:1.6;text-align:center;">
                      ` + content + `
                    </p>
                  </td>
                </tr>
              </table>
            </td>
          </tr>
        </table>
        <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:520px;">
          <tr>
            <td style="padding:20px 40px;text-align:center;">
              <p style="margin:0;color:#57534e;font-size:11px;">
                &copy; trackmy.career
              </p>
            </td>
          </tr>
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`
}

const headingStyle = `margin:0 0 8px;color:#292524;font-size:22px;font-weight:700;letter-spacing:-0.3px;`
const bodyStyle = `margin:0 0 20px;color:#57534e;font-size:15px;line-height:1.7;`
const linkStyle = `color:#4a6b52;font-weight:600;text-decoration:underline;`

// ── Weekly prompt ───────────────────────────────────────────────────────────

var weeklyPromptHTMLTmpl = template.Must(template.New("weekly_prompt_html").Parse(
	htmlHead + htmlCardOpen + `
              <h1 style="` + headingStyle + `">Anything worth writing down from this week?</h1>
              <p style="` + bodyStyle + `">Hi {{.Name}}. A sentence is enough. You can add detail later.</p>
              <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin:0 0 24px;">
                {{range .Questions}}
                <tr>
                  <td style="padding:0 0 10px;">
                    <a href="{{.URL}}" target="_blank" style="display:block;padding:14px 18px;border:1px solid #e0d8ce;border-radius:8px;background-color:#faf8f5;color:#292524;font-size:15px;font-weight:600;text-decoration:none;">{{.Text}}</a>
                  </td>
                </tr>
                {{end}}
              </table>
              {{if .ShowWeeks}}
              <table role="presentation" aria-hidden="true" cellpadding="0" cellspacing="0" style="margin:0 0 8px;">
                <tr>
                  {{range .WeekCells}}
                  <td style="padding:0 4px 0 0;">
                    {{if .Logged}}
                    <div style="width:24px;height:24px;line-height:24px;border-radius:4px;background-color:#5a7a62;color:#ffffff;font-size:13px;text-align:center;{{if .Current}}outline:2px dashed #292524;{{end}}">&#10003;</div>
                    {{else}}
                    <div style="width:24px;height:24px;line-height:24px;border-radius:4px;background-color:#ede7df;{{if .Current}}outline:2px dashed #78716c;{{end}}">&nbsp;</div>
                    {{end}}
                  </td>
                  {{end}}
                </tr>
              </table>
              <p style="margin:0 0 24px;color:#57534e;font-size:14px;line-height:1.6;">You logged wins in {{.WeeksLogged}} of the last 8 weeks.</p>
              {{end}}
              {{if .ComingUp}}
              <h2 style="margin:0 0 8px;color:#292524;font-size:16px;font-weight:700;">Coming up</h2>
              <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin:0 0 24px;">
                {{range .ComingUp}}
                <tr>
                  <td style="padding:0 0 10px;color:#57534e;font-size:14px;line-height:1.6;">
                    {{.Text}}{{if .URL}}<br><a href="{{.URL}}" target="_blank" style="` + linkStyle + `">{{.LinkText}}</a>{{end}}
                  </td>
                </tr>
                {{end}}
              </table>
              {{end}}` +
		smallFooter(`You get this because you turned on the weekly prompt: {{.ScheduleLine}}.<br>
                      <a href="{{.SettingsURL}}" target="_blank" style="color:#57534e;text-decoration:underline;">Change day or time</a>
                      &nbsp;&middot;&nbsp;
                      <a href="{{.UnsubscribePageURL}}" target="_blank" style="color:#57534e;text-decoration:underline;">Turn off the weekly prompt</a>`)))

var weeklyPromptTextTmpl = texttemplate.Must(texttemplate.New("weekly_prompt_text").Parse(
	`Anything worth writing down from this week?

Hi {{.Name}}. A sentence is enough. You can add detail later.
{{range .Questions}}
{{.Text}}
{{.URL}}
{{end}}{{if .ShowWeeks}}
Your last 8 weeks: you logged wins in {{.WeeksLogged}} of the last 8 weeks.
{{end}}{{if .ComingUp}}
Coming up
{{range .ComingUp}}* {{.Text}}
{{if .URL}}  {{.LinkText}}: {{.URL}}
{{end}}{{end}}{{end}}
You get this because you turned on the weekly prompt: {{.ScheduleLine}}.
Change day or time: {{.SettingsURL}}
Turn off the weekly prompt: {{.UnsubscribePageURL}}
`))

// ── Weekly prompt paused ────────────────────────────────────────────────────

var weeklyPromptPausedHTMLTmpl = template.Must(template.New("weekly_prompt_paused_html").Parse(
	htmlHead + htmlCardOpen + `
              <h1 style="` + headingStyle + `">We have paused your weekly prompt</h1>
              <p style="` + bodyStyle + `">Hi {{.Name}}. The last four prompts went by without a new win, so we have stopped sending them for now. Your wins and settings are unchanged.</p>
              <p style="` + bodyStyle + `">If you would like them back, resume with one click. You do not need to sign in.</p>
              <table role="presentation" cellpadding="0" cellspacing="0" style="margin:0 auto 28px;">
                <tr>
                  <td style="border-radius:10px;background-color:#5a7a62;text-align:center;">
                    <a href="{{.ResumePageURL}}" target="_blank" style="display:inline-block;padding:14px 36px;color:#ffffff;font-size:15px;font-weight:600;text-decoration:none;border-radius:10px;">Resume weekly prompt</a>
                  </td>
                </tr>
              </table>
              <p style="margin:0 0 8px;color:#57534e;font-size:14px;line-height:1.6;text-align:center;">
                A different day might suit you better. <a href="{{.SettingsURL}}" target="_blank" style="` + linkStyle + `">Change day or time</a>
              </p>` +
		smallFooter(`You get this because you turned on the weekly prompt. We will not email you about it again unless you resume it.`)))

var weeklyPromptPausedTextTmpl = texttemplate.Must(texttemplate.New("weekly_prompt_paused_text").Parse(
	`We have paused your weekly prompt

Hi {{.Name}}. The last four prompts went by without a new win, so we have stopped sending them for now. Your wins and settings are unchanged.

If you would like them back, resume with one click. You do not need to sign in.

Resume weekly prompt: {{.ResumePageURL}}

A different day might suit you better. Change day or time: {{.SettingsURL}}

You get this because you turned on the weekly prompt. We will not email you about it again unless you resume it.
`))

// ── Review reminder ─────────────────────────────────────────────────────────

var reviewReminderHTMLTmpl = template.Must(template.New("review_reminder_html").Parse(
	htmlHead + htmlCardOpen + `
              <h1 style="` + headingStyle + `">Your {{.Label}} is {{.Relative}}</h1>
              <p style="` + bodyStyle + `">Hi {{.Name}}. Your review for {{.JobTitle}} at {{.Company}} is on {{.ReviewDate}}.</p>
              <p style="` + bodyStyle + `">A review packet gathers your wins since your last review into one page you can share with your manager. The period is filled in for you.</p>
              <table role="presentation" cellpadding="0" cellspacing="0" style="margin:0 auto 28px;">
                <tr>
                  <td style="border-radius:10px;background-color:#5a7a62;text-align:center;">
                    <a href="{{.PacketURL}}" target="_blank" style="display:inline-block;padding:14px 36px;color:#ffffff;font-size:15px;font-weight:600;text-decoration:none;border-radius:10px;">Start your review packet</a>
                  </td>
                </tr>
              </table>
              <p style="margin:0 0 8px;color:#57534e;font-size:14px;line-height:1.6;text-align:center;">
                Review moved? <a href="{{.JobURL}}" target="_blank" style="` + linkStyle + `">Change the review months for this role</a>
              </p>` +
		smallFooter(`You get this because review reminders are on for this role.
                      <a href="{{.SettingsURL}}" target="_blank" style="color:#57534e;text-decoration:underline;">Change how early we remind you</a>`)))

var reviewReminderTextTmpl = texttemplate.Must(texttemplate.New("review_reminder_text").Parse(
	`Your {{.Label}} is {{.Relative}}

Hi {{.Name}}. Your review for {{.JobTitle}} at {{.Company}} is on {{.ReviewDate}}.

A review packet gathers your wins since your last review into one page you can share with your manager. The period is filled in for you.

Start your review packet: {{.PacketURL}}

Review moved? Change the review months for this role: {{.JobURL}}

You get this because review reminders are on for this role.
Change how early we remind you: {{.SettingsURL}}
`))

// ── Sending ─────────────────────────────────────────────────────────────────

// SendWeeklyPrompt sends the weekly prompt, with List-Unsubscribe headers
// when a one-click URL is available.
func (m *SMTPMailer) SendWeeklyPrompt(to, name string, data WeeklyPromptData) error {
	view := newWeeklyPromptView(name, data)
	htmlBody, err := renderTemplate(weeklyPromptHTMLTmpl, view)
	if err != nil {
		return fmt.Errorf("rendering weekly prompt HTML: %w", err)
	}
	textBody, err := renderText(weeklyPromptTextTmpl, view)
	if err != nil {
		return fmt.Errorf("rendering weekly prompt text: %w", err)
	}
	return m.sendMessage(to, weeklyPromptSubject, htmlBody, textBody, listUnsubscribeHeaders(data.OneClickURL))
}

// SendWeeklyPromptPaused sends the auto pause notice.
func (m *SMTPMailer) SendWeeklyPromptPaused(to, name string, data WeeklyPromptPausedData) error {
	view := pausedView{Name: name, WeeklyPromptPausedData: data}
	htmlBody, err := renderTemplate(weeklyPromptPausedHTMLTmpl, view)
	if err != nil {
		return fmt.Errorf("rendering weekly prompt paused HTML: %w", err)
	}
	textBody, err := renderText(weeklyPromptPausedTextTmpl, view)
	if err != nil {
		return fmt.Errorf("rendering weekly prompt paused text: %w", err)
	}
	return m.sendMessage(to, weeklyPromptPausedSubject, htmlBody, textBody, nil)
}

// SendReviewReminder sends a performance review reminder.
func (m *SMTPMailer) SendReviewReminder(to, name string, data ReviewReminderData) error {
	view := reviewView{Name: name, ReviewReminderData: data}
	htmlBody, err := renderTemplate(reviewReminderHTMLTmpl, view)
	if err != nil {
		return fmt.Errorf("rendering review reminder HTML: %w", err)
	}
	textBody, err := renderText(reviewReminderTextTmpl, view)
	if err != nil {
		return fmt.Errorf("rendering review reminder text: %w", err)
	}
	return m.sendMessage(to, reviewReminderSubject(data), htmlBody, textBody, nil)
}

// listUnsubscribeHeaders returns the RFC 8058 header pair, or nil when there
// is no one-click URL. No mailto variant: the service has no inbound mail, so
// a mailto address would silently drop requests.
func listUnsubscribeHeaders(oneClickURL string) []header {
	if oneClickURL == "" {
		return nil
	}
	return []header{
		{Name: "List-Unsubscribe", Value: "<" + oneClickURL + ">"},
		{Name: "List-Unsubscribe-Post", Value: "List-Unsubscribe=One-Click"},
	}
}

// NoopMailer versions log the subject and recipient but never a token, since
// the URLs in these emails carry bearer tokens.

func (m *NoopMailer) SendWeeklyPrompt(to, name string, data WeeklyPromptData) error {
	slog.Info("noop mailer: weekly prompt",
		"to", to,
		"subject", weeklyPromptSubject,
		"name", name,
		"questions", len(data.Questions),
		"coming_up", len(data.ComingUp),
		"unsubscribe_url", "[redacted]",
	)
	return nil
}

func (m *NoopMailer) SendWeeklyPromptPaused(to, name string, _ WeeklyPromptPausedData) error {
	slog.Info("noop mailer: weekly prompt paused",
		"to", to,
		"subject", weeklyPromptPausedSubject,
		"name", name,
		"resume_url", "[redacted]",
	)
	return nil
}

func (m *NoopMailer) SendReviewReminder(to, name string, data ReviewReminderData) error {
	slog.Info("noop mailer: review reminder",
		"to", to,
		"subject", reviewReminderSubject(data),
		"name", name,
		"packet_url", data.PacketURL,
	)
	return nil
}
