package acceptance

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/textproto"
	"strings"
	"testing"
	"time"

	smtpconfig "github.com/reina0721/dokidoki/backend/extensions/integrations/smtp/internal"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/smtp/internal/delivery"
)

func TestVerificationOverStartTLS(t *testing.T) {
	for _, tc := range []struct {
		name     string
		dropQuit bool
	}{{"normal delivery", false}, {"disconnect after DATA accepted", true}} {
		t.Run(tc.name, func(t *testing.T) { sendVerificationOverStartTLS(t, tc.dropQuit) })
	}
}

func sendVerificationOverStartTLS(t *testing.T, dropQuit bool) {
	certServer := httptest.NewTLSServer(http.NotFoundHandler())
	defer certServer.Close()
	roots := x509.NewCertPool()
	roots.AddCert(certServer.Certificate())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan error, 1)
	go func() { done <- receiveTestMail(listener, certServer.TLS, dropQuit) }()
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	mailer := delivery.New(smtpconfig.SMTP{Host: host, Port: port, Username: "test", Password: "test", From: "DokiDoki <sender@example.test>"})
	mailer.TLS.RootCAs = roots
	subject := "DokiDoki · ログインの確認"
	body := "<p lang=\"ja\">次のコードを入力して、DokiDoki にログインしてください。</p><b>003964</b>"
	if err = mailer.SendVerification(t.Context(), "tester@example.test", subject, body); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if err = mailer.SendVerification(context.Background(), "a@example.test\r\nBcc: x@example.test", subject, body); err == nil {
		t.Fatal("invalid recipient accepted")
	}
}

func receiveTestMail(listener net.Listener, cfg *tls.Config, dropQuit bool) error {
	conn, err := listener.Accept()
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(8 * time.Second))
	proto := textproto.NewConn(conn)
	proto.PrintfLine("220 test ESMTP")
	ehlo, err := proto.ReadLine()
	if err != nil || !strings.HasPrefix(ehlo, "EHLO ") {
		return fmt.Errorf("expected EHLO: %s", ehlo)
	}
	proto.PrintfLine("250-test\r\n250 STARTTLS")
	start, err := proto.ReadLine()
	if err != nil || start != "STARTTLS" {
		return fmt.Errorf("expected STARTTLS: %s", start)
	}
	proto.PrintfLine("220 ready")
	secure := tls.Server(conn, cfg.Clone())
	if err = secure.Handshake(); err != nil {
		return err
	}
	proto = textproto.NewConn(secure)
	for _, step := range [][2]string{{"EHLO ", "250-test\r\n250 AUTH PLAIN"}, {"AUTH PLAIN ", "235 authenticated"}, {"MAIL FROM:<sender@example.test>", "250 ok"}, {"RCPT TO:<tester@example.test>", "250 ok"}, {"DATA", "354 continue"}} {
		line, e := proto.ReadLine()
		if e != nil || !strings.HasPrefix(line, step[0]) {
			return fmt.Errorf("unexpected command for %s", step[0])
		}
		proto.PrintfLine("%s", step[1])
	}
	msg, err := mail.ReadMessage(bufio.NewReader(proto.DotReader()))
	if err != nil {
		return err
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if err != nil || !strings.HasPrefix(subject, "DokiDoki") {
		return fmt.Errorf("invalid subject")
	}
	content, err := io.ReadAll(quotedprintable.NewReader(msg.Body))
	if err != nil || !strings.Contains(string(content), "003964") {
		return fmt.Errorf("missing verification code")
	}
	proto.PrintfLine("250 queued")
	if line, e := proto.ReadLine(); e != nil || line != "QUIT" {
		return fmt.Errorf("expected QUIT")
	}
	if dropQuit {
		return nil
	}
	return proto.PrintfLine("221 bye")
}
