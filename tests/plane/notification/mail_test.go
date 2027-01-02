package notification_test

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/notification"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/tests/testkit"
)

// mailServer takes one message. It offers STARTTLS if asked to, and refuses
// the recipient if the answer to RCPT says so.
func mailServer(t *testing.T, startTLS bool, rcpt string) (port int, got <-chan string) {
	t.Helper()
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	said := make(chan string, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		var all strings.Builder
		defer func() { said <- all.String() }()
		in := bufio.NewReader(conn)
		answer := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
		answer("220 mail")
		data := false
		for {
			line, err := in.ReadString('\n')
			if err != nil {
				return
			}
			all.WriteString(line)
			word, _, _ := strings.Cut(strings.TrimSpace(line), " ")
			switch {
			case data:
				if line == ".\r\n" {
					data = false
					answer("250 ok")
				}
			case word == "EHLO" && startTLS:
				answer("250-mail\r\n250 STARTTLS")
			case word == "STARTTLS":
				// No TLS follows: the handshake has to fail.
				answer("220 go")
				answer("not TLS")
				return
			case word == "AUTH":
				answer("235 ok")
			case word == "RCPT":
				answer(rcpt)
			case word == "DATA":
				data = true
				answer("354 send")
			case word == "QUIT":
				answer("221 bye")
				return
			default:
				answer("250 ok")
			}
		}
	}()
	return l.Addr().(*net.TCPAddr).Port, said
}

func TestMail(t *testing.T) {
	db := testkit.Start(t).DB
	log, err := logger.New(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	notifier := notification.NewNotifier(db, log)
	send := func(startTLS, encrypt bool, rcpt string) (string, error) {
		t.Helper()
		port, got := mailServer(t, startTLS, rcpt)
		err := db.Model(&models.SystemSettings{}).Where("1 = 1").Updates(map[string]any{
			"smtp_host": "127.0.0.1", "smtp_port": port, "smtp_from": "tide@example.com",
			"smtp_username": "tide", "smtp_password": "s3cret", "smtp_tls_enabled": encrypt,
		}).Error
		if err != nil {
			t.Fatal(err)
		}
		err = notifier.Test(context.Background(), "email")
		return <-got, err
	}

	said, err := send(false, false, "250 ok")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"MAIL FROM:<tide@example.com>", "Subject: [Tidefly] Tidefly Test Notification"} {
		if !strings.Contains(said, want) {
			t.Errorf("%q is missing in %s", want, said)
		}
	}
	if said, err = send(false, false, "550 no such box"); err == nil || !strings.Contains(err.Error(), "RCPT") {
		t.Errorf("refused recipient: %v, %s", err, said)
	}
	// A connection that cannot be encrypted gets neither password nor message.
	if said, err = send(true, true, "250 ok"); err == nil {
		t.Error("broken STARTTLS: no error")
	}
	if strings.Contains(said, "AUTH") || strings.Contains(said, "MAIL") {
		t.Errorf("sent in the clear: %s", said)
	}
}
