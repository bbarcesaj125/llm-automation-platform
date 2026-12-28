package adapters

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/bbarcesaj125/llm-automation-platform/services/newsletter-service/internal/domain"
)

func TestBuildEmailMessage(t *testing.T) {
	message := buildEmailMessage("sender@example.com", "Maya Kaya · youssef.here", domain.EmailMessage{
		To:      []string{"first@example.com", "second@example.com"},
		Subject: "Weekly Newsletter",
		HTML:    "<html><body>Hello</body></html>",
	})
	parsedMessage, err := mail.ReadMessage(strings.NewReader(message))
	if err != nil {
		t.Fatalf("parse message: %v", err)
	}
	from, err := mail.ParseAddress(parsedMessage.Header.Get("From"))
	if err != nil {
		t.Fatalf("parse From header: %v", err)
	}
	if from.Name != "Maya Kaya · youssef.here" || from.Address != "sender@example.com" {
		t.Fatalf("From = %+v", from)
	}
	for _, want := range []string{
		"To: first@example.com, second@example.com\r\n",
		"Subject: Weekly Newsletter\r\n",
		"Content-Type: text/html; charset=UTF-8\r\n",
	} {
		if !strings.Contains(message, want) {
			t.Fatalf("message missing %q:\n%s", want, message)
		}
	}
	bodyStart := strings.Index(message, "\r\n\r\n")
	if bodyStart < 0 {
		t.Fatal("message missing header/body separator")
	}
	encoded := strings.NewReplacer("\r", "", "\n", "").Replace(message[bodyStart+4:])
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if string(decoded) != "<html><body>Hello</body></html>" {
		t.Fatalf("decoded body = %q", decoded)
	}
}

func TestSMTPClientSend(t *testing.T) {
	cert := testCertificate(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	type result struct {
		authLine string
		data     string
		err      error
	}
	results := make(chan result, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			results <- result{err: err}
			return
		}
		defer conn.Close()
		authLine, data, err := serveFakeSMTP(conn, cert, t)
		results <- result{authLine: authLine, data: data, err: err}
	}()

	port := listener.Addr().(*net.TCPAddr).Port
	client := NewSMTPClient("127.0.0.1", port, "starttls", "sender@example.com", "secret", "sender@example.com", "", time.Second)
	client.tlsConfig = &tls.Config{InsecureSkipVerify: true} // testing only

	count, err := client.Send(context.Background(), domain.EmailMessage{
		To:      []string{"recipient@example.com"},
		Subject: "Weekly",
		HTML:    "<html>Hello</html>",
	})
	if err != nil {
		t.Fatalf("Send returned error: %v", err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}

	res := <-results
	if res.err != nil {
		t.Fatalf("fake SMTP server error: %v", res.err)
	}
	expectedAuth := "AUTH PLAIN " + base64.StdEncoding.EncodeToString([]byte("\x00sender@example.com\x00secret"))
	if res.authLine != expectedAuth {
		t.Fatalf("auth line = %q, want %q", res.authLine, expectedAuth)
	}
	if !strings.Contains(res.data, "To: recipient@example.com") || !strings.Contains(res.data, "Content-Type: text/html") {
		t.Fatalf("unexpected message data: %q", res.data)
	}
}

func serveFakeSMTP(conn net.Conn, cert tls.Certificate, t *testing.T) (string, string, error) {
	t.Helper()
	reader := bufio.NewReader(conn)
	write := func(line string) error {
		_, err := conn.Write([]byte(line + "\r\n"))
		return err
	}
	if err := write("220 localhost ESMTP"); err != nil {
		return "", "", err
	}
	tlsActive := false
	authLine := ""
	data := ""
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return authLine, data, err
		}
		line = strings.TrimRight(line, "\r\n")
		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(upper, "EHLO"):
			if tlsActive {
				_ = write("250-localhost")
				_ = write("250 AUTH PLAIN")
			} else {
				_ = write("250-localhost")
				_ = write("250-STARTTLS")
				_ = write("250 AUTH PLAIN")
			}
		case strings.HasPrefix(upper, "STARTTLS"):
			if err := write("220 2.2.0 Ready"); err != nil {
				return authLine, data, err
			}
			tlsConn := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{cert}})
			if err := tlsConn.Handshake(); err != nil {
				return authLine, data, err
			}
			conn = tlsConn
			reader = bufio.NewReader(conn)
			tlsActive = true
		case strings.HasPrefix(upper, "AUTH"):
			authLine = line
			_ = write("235 2.7.0 Authentication successful")
		case strings.HasPrefix(upper, "MAIL"), strings.HasPrefix(upper, "RCPT"):
			_ = write("250 OK")
		case strings.HasPrefix(upper, "DATA"):
			_ = write("354 End data with <CR><LF>.<CR><LF>")
			var builder strings.Builder
			for {
				part, err := reader.ReadString('\n')
				if err != nil {
					return authLine, data, err
				}
				if part == ".\r\n" {
					break
				}
				builder.WriteString(part)
			}
			data = builder.String()
			_ = write("250 2.0.0 OK")
		case strings.HasPrefix(upper, "QUIT"):
			_ = write("221 Bye")
			return authLine, data, nil
		default:
			_ = write("250 OK")
		}
	}
}

func testCertificate(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}
