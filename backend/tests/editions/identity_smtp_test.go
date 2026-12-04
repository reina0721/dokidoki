package editions_test

import (
	"bufio"
	"crypto/tls"
	"encoding/pem"
	"fmt"
	"io"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// DATA is held until the independent storage reader has observed the committed
// reservation. Dropping the final response models an indeterminate handoff.
type incomingMail struct {
	address, body string
	finish        chan string
}
type smtpPeer struct {
	settings []string
	received chan incomingMail
	failures chan error
}

func verificationPeer(t *testing.T) *smtpPeer {
	t.Helper()
	cert := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(cert.Close)
	ca := filepath.Join(t.TempDir(), "peer.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	peer := &smtpPeer{settings: []string{"SMTP_ENDPOINT=" + host, "SMTP_PORT=" + port, "SMTP_USER_NAME=fixture", "SMTP_PASSWORD=fixture", "DOKIDOKI_EMAIL_SENDER_ADDRESS=sender@example.test", "SSL_CERT_FILE=" + ca}, received: make(chan incomingMail, 1), failures: make(chan error, 8)}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				if err := peer.serve(conn, cert.TLS); err != nil {
					peer.failures <- err
				}
			}()
		}
	}()
	return peer
}
func (p *smtpPeer) serve(conn net.Conn, cfg *tls.Config) error {
	if err := conn.SetDeadline(time.Now().Add(30 * time.Second)); err != nil {
		return err
	}
	proto := textproto.NewConn(conn)
	exchange := func(prefix, reply string) (string, error) {
		line, err := proto.ReadLine()
		if err != nil {
			return "", err
		}
		if !strings.HasPrefix(line, prefix) {
			return "", fmt.Errorf("expected SMTP %s", prefix)
		}
		return line, proto.PrintfLine("%s", reply)
	}
	if err := proto.PrintfLine("220 test ESMTP"); err != nil {
		return err
	}
	if _, err := exchange("EHLO ", "250-test\r\n250 STARTTLS"); err != nil {
		return err
	}
	if _, err := exchange("STARTTLS", "220 ready"); err != nil {
		return err
	}
	secure := tls.Server(conn, cfg.Clone())
	if err := secure.Handshake(); err != nil {
		return err
	}
	proto = textproto.NewConn(secure)
	if _, err := exchange("EHLO ", "250-test\r\n250 AUTH PLAIN"); err != nil {
		return err
	}
	if _, err := exchange("AUTH PLAIN ", "235 authenticated"); err != nil {
		return err
	}
	if _, err := exchange("MAIL FROM:", "250 ok"); err != nil {
		return err
	}
	address, err := exchange("RCPT TO:", "250 ok")
	if err != nil {
		return err
	}
	if _, err = exchange("DATA", "354 continue"); err != nil {
		return err
	}
	msg, err := mail.ReadMessage(bufio.NewReader(proto.DotReader()))
	if err != nil {
		return err
	}
	body, err := io.ReadAll(quotedprintable.NewReader(msg.Body))
	if err != nil {
		return err
	}
	first := strings.IndexByte(address, '<')
	last := strings.IndexByte(address, '>')
	if first < 0 || last < first {
		return fmt.Errorf("invalid recipient envelope")
	}
	item := incomingMail{address: address[first+1 : last], body: string(body), finish: make(chan string, 1)}
	p.received <- item
	select {
	case mode := <-item.finish:
		switch mode {
		case "lost":
			return nil
		case "reject":
			return proto.PrintfLine("550 refused")
		case "accept":
			if err = proto.PrintfLine("250 accepted"); err != nil {
				return err
			}
			_, err = exchange("QUIT", "221 bye")
			return err
		default:
			return fmt.Errorf("invalid fixture delivery decision")
		}
	case <-time.After(20 * time.Second):
		return fmt.Errorf("SMTP test response timed out")
	}
}
