package gosta

import (
	"net/smtp"
	"strings"
)

// Mail message.
type Mail struct {
	From    string
	To      []string
	Cc      []string
	Bcc     []string
	Subject string
	HTML    string
	Text    string
	ReplyTo string
	Headers map[string]string
}

// Mailable builds a mail.
type Mailable interface{ Build(m Mail) Mail }

// Mailer sends mail.
type Mailer interface{ Send(m Mail) error }

// LogMailer logs mail.
type LogMailer struct{}

func (LogMailer) Send(m Mail) error {
	Info("[mail] to=%s subject=%s\n%s", strings.Join(m.To, ","), m.Subject, renderMail(m))
	return nil
}

// NullMailer discards mail.
type NullMailer struct{}

func (NullMailer) Send(m Mail) error { return nil }

// SmtpMailer minimal SMTP (no TLS).
type SmtpMailer struct {
	Host     string
	Port     string
	Username string
	Password string
	From     string
}

func (m Mail) WithSubject(s string) Mail { m.Subject = s; return m }

func (s SmtpMailer) Send(m Mail) error {
	from := m.From
	if from == "" {
		from = s.From
	}
	addr := s.Host + ":" + s.Port
	var auth smtp.Auth
	if s.Username != "" {
		auth = smtp.PlainAuth("", s.Username, s.Password, s.Host)
	}
	recipients := append([]string{}, m.To...)
	recipients = append(recipients, m.Cc...)
	recipients = append(recipients, m.Bcc...)
	body := renderMail(m)
	body = strings.ReplaceAll(body, "\n", "\r\n")
	return smtp.SendMail(addr, auth, from, recipients, []byte(body))
}

func renderMail(m Mail) string {
	var sb strings.Builder
	from := m.From
	if from == "" {
		from = "no-reply@example.com"
	}
	sb.WriteString("From: " + from + "\r\n")
	sb.WriteString("To: " + strings.Join(m.To, ", ") + "\r\n")
	if len(m.Cc) > 0 {
		sb.WriteString("Cc: " + strings.Join(m.Cc, ", ") + "\r\n")
	}
	if m.ReplyTo != "" {
		sb.WriteString("Reply-To: " + m.ReplyTo + "\r\n")
	}
	sb.WriteString("Subject: " + m.Subject + "\r\n")
	sb.WriteString("MIME-Version: 1.0\r\n")
	for k, v := range m.Headers {
		sb.WriteString(k + ": " + v + "\r\n")
	}
	if m.HTML != "" {
		sb.WriteString("Content-Type: text/html; charset=utf-8\r\n\r\n")
		sb.WriteString(m.HTML)
	} else {
		sb.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n")
		sb.WriteString(m.Text)
	}
	return sb.String()
}

// SendMailable sends a Mailable.
func SendMailable(mailer Mailer, m Mailable, base Mail) error { return mailer.Send(m.Build(base)) }
