package clientcommon

import (
	"bytes"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

// #186: a message with From, To and Subject only was bounced by a strict
// server after it had been accepted. Every header it needs is written, once,
// in a fixed order, and the message reads back as it was meant.
func TestBuildMessageHeaders(t *testing.T) {
	now := time.Date(2026, 12, 24, 9, 5, 7, 0, time.FixedZone("", 3600))
	body := "Backup of host1: Success\nNew chunks: 12\n\nZusammenfassung: Größe 3 GB\n"
	subject := "Salvanza: Sicherung erfolgreich (Größe)"
	msg, err := buildMessage("Backups <backup@example.com>", []string{"a@example.com", " Bob <b@example.org> ", ""}, subject, body, now, "<1.ab@example.com>")
	if err != nil {
		t.Fatal(err)
	}

	head := string(msg[:bytes.Index(msg, []byte("\r\n\r\n"))])
	var names []string
	for _, line := range strings.Split(head, "\r\n") {
		names = append(names, line[:strings.Index(line, ":")])
	}
	want := "Date From To Subject Message-ID MIME-Version Content-Type Content-Transfer-Encoding"
	if got := strings.Join(names, " "); got != want {
		t.Fatalf("headers %q; want %q", got, want)
	}

	m, err := mail.ReadMessage(bytes.NewReader(msg))
	if err != nil {
		t.Fatal(err)
	}
	if d, err := m.Header.Date(); err != nil || !d.Equal(now) {
		t.Errorf("Date %v (%v); want %v", d, err, now)
	}
	if got := m.Header.Get("From"); got != `"Backups" <backup@example.com>` {
		t.Errorf("From %q", got)
	}
	to, err := m.Header.AddressList("To")
	if err != nil || len(to) != 2 || to[0].Address != "a@example.com" || to[1].Address != "b@example.org" || to[1].Name != "Bob" {
		t.Errorf("To %v (%v)", to, err)
	}
	var dec mime.WordDecoder
	if got, err := dec.DecodeHeader(m.Header.Get("Subject")); err != nil || got != subject {
		t.Errorf("Subject %q (%v); want %q", got, err, subject)
	}
	if strings.ContainsFunc(m.Header.Get("Subject"), func(r rune) bool { return r > 127 }) {
		t.Errorf("Subject not encoded: %q", m.Header.Get("Subject"))
	}
	if got := m.Header.Get("Message-ID"); got != "<1.ab@example.com>" {
		t.Errorf("Message-ID %q", got)
	}
	if got := m.Header.Get("MIME-Version"); got != "1.0" {
		t.Errorf("MIME-Version %q", got)
	}
	if mt, params, err := mime.ParseMediaType(m.Header.Get("Content-Type")); err != nil || mt != "text/plain" || params["charset"] != "utf-8" {
		t.Errorf("Content-Type %q (%v)", m.Header.Get("Content-Type"), err)
	}

	raw, err := io.ReadAll(m.Body)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.ContainsFunc(raw, func(r rune) bool { return r > 127 }) {
		t.Errorf("body is not 7-bit: %q", raw)
	}
	got, err := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.ReplaceAll(body, "\n", "\r\n"); string(got) != want {
		t.Errorf("body %q; want %q", got, want)
	}
}

// A line break in a subject (a template's, for one) cannot start a header
// of its own.
func TestBuildMessageNoHeaderInjection(t *testing.T) {
	msg, err := buildMessage("backup@example.com", []string{"a@example.com"}, "Report\r\nBcc: evil@example.net", "x", time.Now(), "<1@example.com>")
	if err != nil {
		t.Fatal(err)
	}
	m, err := mail.ReadMessage(bytes.NewReader(msg))
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Header.Get("Bcc"); got != "" {
		t.Errorf("Bcc header %q made from the subject", got)
	}
	if got := m.Header.Get("Subject"); got != "Report Bcc: evil@example.net" {
		t.Errorf("Subject %q", got)
	}
}

// SendMail through a small SMTP server: what arrives after DATA is the
// message with every header, the body's lines end in CRLF once (not CRCRLF),
// and each recipient gets its own RCPT TO.
func TestSendMailOverSMTP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	type result struct {
		rcpts []string
		data  []byte
		err   error
	}
	done := make(chan result, 1)
	go func() {
		var res result
		defer func() { done <- res }()
		conn, err := ln.Accept()
		if err != nil {
			res.err = err
			return
		}
		defer conn.Close()
		tp := textproto.NewConn(conn)
		_ = tp.PrintfLine("220 test ESMTP")
		for {
			line, err := tp.ReadLine()
			if err != nil {
				res.err = err
				return
			}
			cmd := strings.ToUpper(line)
			switch {
			case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
				_ = tp.PrintfLine("250 test")
			case strings.HasPrefix(cmd, "MAIL FROM:"):
				_ = tp.PrintfLine("250 ok")
			case strings.HasPrefix(cmd, "RCPT TO:"):
				res.rcpts = append(res.rcpts, line[len("RCPT TO:"):])
				_ = tp.PrintfLine("250 ok")
			case cmd == "DATA":
				_ = tp.PrintfLine("354 go on")
				res.data, res.err = tp.ReadDotBytes()
				_ = tp.PrintfLine("250 queued")
			case cmd == "QUIT":
				_ = tp.PrintfLine("221 bye")
				return
			default:
				_ = tp.PrintfLine("502 not here")
			}
		}
	}()

	c, err := smtp.Dial(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if err := SendMail("Backups <backup@example.com>", "a@example.com, Bob <b@example.org>", "Report", "line one\nline two\r\n", c); err != nil {
		t.Fatal(err)
	}
	_ = c.Quit()
	res := <-done
	if res.err != nil {
		t.Fatal(res.err)
	}
	if got := strings.Join(res.rcpts, " "); got != "<a@example.com> <b@example.org>" {
		t.Errorf("RCPT TO %q", got)
	}
	// ReadDotBytes gives the data with CRLF made LF: a CR left over means
	// the message had CRCRLF.
	if bytes.Contains(res.data, []byte("\r")) {
		t.Errorf("CR left in the data: %q", res.data)
	}
	m, err := mail.ReadMessage(bytes.NewReader(res.data))
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"Date", "From", "To", "Subject", "Message-ID", "MIME-Version", "Content-Type"} {
		if m.Header.Get(h) == "" {
			t.Errorf("no %s header", h)
		}
	}
	if !strings.HasSuffix(m.Header.Get("Message-ID"), "@example.com>") {
		t.Errorf("Message-ID %q", m.Header.Get("Message-ID"))
	}
	body, _ := io.ReadAll(quotedprintable.NewReader(m.Body))
	if got := strings.ReplaceAll(string(body), "\r\n", "\n"); got != "line one\nline two\n" {
		t.Errorf("body %q", body)
	}
}

func TestNewMessageID(t *testing.T) {
	for from, domain := range map[string]string{
		"backup@example.com":                "example.com",
		"Backups <backup@mail.example.org>": "mail.example.org",
		"no-at-sign":                        "localhost",
		"trailing@":                         "localhost",
	} {
		id := newMessageID(from)
		if !strings.HasPrefix(id, "<") || !strings.HasSuffix(id, "@"+domain+">") {
			t.Errorf("newMessageID(%q) = %q; want <...@%s>", from, id, domain)
		}
		if _, err := mail.ParseAddress("x " + id); err != nil {
			t.Errorf("newMessageID(%q) = %q is not an addr-spec: %v", from, id, err)
		}
	}
	if newMessageID("a@example.com") == newMessageID("a@example.com") {
		t.Error("two Message-IDs are the same")
	}
}
