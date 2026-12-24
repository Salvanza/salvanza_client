package clientcommon

import (
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"regexp"
	"strings"
	"testing"
	"time"
)

// sendToFakeServer runs SendMail against an SMTP server inside the test and
// returns what arrived after DATA (line ends as "\n").
func sendToFakeServer(t *testing.T, from, to, subject, body string) string {
	t.Helper()
	clientConn, serverConn := net.Pipe()
	deadline := time.Now().Add(10 * time.Second)
	_ = clientConn.SetDeadline(deadline)
	_ = serverConn.SetDeadline(deadline)

	data := make(chan string, 1)
	go func() {
		defer close(data)
		defer func() { _ = serverConn.Close() }()
		s := textproto.NewConn(serverConn)
		_ = s.PrintfLine("220 fake ESMTP")
		for {
			line, err := s.ReadLine()
			if err != nil {
				return
			}
			if line != "DATA" {
				_ = s.PrintfLine("250 ok")
				continue
			}
			_ = s.PrintfLine("354 go on")
			msg, err := s.ReadDotBytes()
			if err != nil {
				return
			}
			data <- string(msg)
			_ = s.PrintfLine("250 ok")
		}
	}()

	c, err := smtp.NewClient(clientConn, "localhost")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if err := SendMail(from, to, subject, body, c); err != nil {
		t.Fatal(err)
	}
	return <-data
}

func parseMessage(t *testing.T, raw string) (*mail.Message, string) {
	t.Helper()
	m, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("not a mail message: %v\n%s", err, raw)
	}
	r := m.Body
	if strings.EqualFold(m.Header.Get("Content-Transfer-Encoding"), "quoted-printable") {
		r = quotedprintable.NewReader(r)
	}
	body, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return m, strings.ReplaceAll(string(body), "\r\n", "\n")
}

// TestSendMailMessage: strict servers bounce a message without a Date, and
// text outside ASCII needs a charset and an encoding (issue #186).
func TestSendMailMessage(t *testing.T) {
	subject := "Échec de la sauvegarde « Données » – vérifiez le journal des opérations"
	body := "Résumé = échec.\n.a line starting with a dot\n" + strings.Repeat("ü", 600) + "\nend\n"
	raw := sendToFakeServer(t, "Sauvegarde Étienne <backup@example.com>",
		"Zoë <zoe@example.org>, admin@example.org", subject, body)

	// Only ASCII in lines no longer than SMTP allows, so no server extension
	// is needed.
	for _, line := range strings.Split(raw, "\n") {
		if len(line) > 998 {
			t.Errorf("a line of %d bytes", len(line))
		}
		for i := 0; i < len(line); i++ {
			if line[i] >= 0x80 {
				t.Errorf("not ASCII: %q", line)
				break
			}
		}
	}

	m, got := parseMessage(t, raw)
	if got != body {
		t.Errorf("body %q, want %q", got, body)
	}
	if _, err := m.Header.Date(); err != nil {
		t.Errorf("Date %q: %v", m.Header.Get("Date"), err)
	}
	id := m.Header.Get("Message-Id")
	if !regexp.MustCompile(`^<[0-9a-f]{32}@example\.com>$`).MatchString(id) {
		t.Errorf("Message-ID %q", id)
	}
	if v := m.Header.Get("Mime-Version"); v != "1.0" {
		t.Errorf("MIME-Version %q", v)
	}
	mediaType, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if err != nil || mediaType != "text/plain" || params["charset"] != "utf-8" {
		t.Errorf("Content-Type %q", m.Header.Get("Content-Type"))
	}
	if s, err := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject")); err != nil || s != subject {
		t.Errorf("Subject %q (%v), want %q", s, err, subject)
	}
	from, err := m.Header.AddressList("From")
	if err != nil || len(from) != 1 || from[0].Name != "Sauvegarde Étienne" || from[0].Address != "backup@example.com" {
		t.Errorf("From %q: %v %v", m.Header.Get("From"), from, err)
	}
	to, err := m.Header.AddressList("To")
	if err != nil || len(to) != 2 || to[0].Name != "Zoë" || to[1].Address != "admin@example.org" {
		t.Errorf("To %q: %v %v", m.Header.Get("To"), to, err)
	}

	var names []string
	head, _, _ := strings.Cut(raw, "\n\n")
	for _, line := range strings.Split(head, "\n") {
		if name, _, ok := strings.Cut(line, ":"); ok && !strings.HasPrefix(line, " ") {
			names = append(names, name)
		}
	}
	want := "From,To,Subject,Date,Message-ID,MIME-Version,Content-Type,Content-Transfer-Encoding"
	if order := strings.Join(names, ","); order != want {
		t.Errorf("headers %s, want %s", order, want)
	}
}

// A line break in a subject template must not start a header of its own, and
// a sender with no domain still gets a well-formed Message-ID.
func TestSendMailHeaderValues(t *testing.T) {
	raw := sendToFakeServer(t, "backup", "admin@example.org",
		"Backup Failed\r\nBcc: other@example.org\nX-Extra: 1\r", "text\r\n")
	m, got := parseMessage(t, raw)
	if m.Header.Get("Bcc") != "" || m.Header.Get("X-Extra") != "" {
		t.Errorf("the subject added a header:\n%s", raw)
	}
	if s := m.Header.Get("Subject"); s != "Backup Failed Bcc: other@example.org X-Extra: 1" {
		t.Errorf("Subject %q", s)
	}
	if got != "text\n" {
		t.Errorf("body %q", got)
	}
	if v := m.Header.Get("From"); v != "backup" {
		t.Errorf("From %q", v)
	}
	if id := m.Header.Get("Message-Id"); !strings.HasSuffix(id, "@localhost>") {
		t.Errorf("Message-ID %q", id)
	}
}

// An address with a line break inside is refused by the envelope (MAIL FROM,
// RCPT TO), so it never reaches the headers.
func TestSendMailAddressLineBreak(t *testing.T) {
	for _, c := range [][2]string{
		{"backup\r\nBcc: other@example.org", "admin@example.org"},
		{"backup@example.com", "admin\r\nBcc: other@example.org"},
	} {
		clientConn, serverConn := net.Pipe()
		_ = clientConn.SetDeadline(time.Now().Add(10 * time.Second))
		sawData := make(chan bool, 1)
		go func() {
			s := textproto.NewConn(serverConn)
			_ = s.PrintfLine("220 fake ESMTP")
			data := false
			for {
				line, err := s.ReadLine()
				if err != nil {
					break
				}
				data = data || line == "DATA"
				_ = s.PrintfLine("250 ok")
			}
			sawData <- data
		}()
		client, err := smtp.NewClient(clientConn, "localhost")
		if err != nil {
			t.Fatal(err)
		}
		if err := SendMail(c[0], c[1], "subject", "body", client); err == nil {
			t.Errorf("from %q to %q: sent", c[0], c[1])
		}
		_ = client.Close()
		if <-sawData {
			t.Errorf("from %q to %q: reached DATA", c[0], c[1])
		}
		_ = serverConn.Close()
	}
}
