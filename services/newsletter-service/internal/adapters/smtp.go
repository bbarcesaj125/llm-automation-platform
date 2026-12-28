package adapters

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/bbarcesaj125/llm-automation-platform/services/newsletter-service/internal/domain"
	"github.com/bbarcesaj125/llm-automation-platform/services/newsletter-service/internal/service"
)

type SMTPClient struct {
	host      string
	port      int
	tlsMode   string
	username  string
	password  string
	from      string
	fromName  string
	timeout   time.Duration
	tlsConfig *tls.Config
}

func NewSMTPClient(host string, port int, tlsMode, username, password, from, fromName string, timeout time.Duration) *SMTPClient {
	return &SMTPClient{
		host:     host,
		port:     port,
		tlsMode:  tlsMode,
		username: username,
		password: password,
		from:     from,
		fromName: fromName,
		timeout:  timeout,
	}
}

func (c *SMTPClient) Send(ctx context.Context, message domain.EmailMessage) (int, error) {
	address := net.JoinHostPort(c.host, strconv.Itoa(c.port))
	deadline := time.Now().Add(c.timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}

	dialer := &net.Dialer{Timeout: c.timeout}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return 0, classifyTransportError(ctx, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(deadline)

	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	tlsConfig := c.tlsConfig
	if tlsConfig == nil {
		tlsConfig = &tls.Config{
			ServerName: c.host,
			MinVersion: tls.VersionTLS12,
		}
	}
	if c.tlsMode == "tls" {
		tlsConn := tls.Client(conn, tlsConfig)
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			return 0, service.NewError("email_tls_failed", "SMTP TLS handshake failed", false)
		}
		conn = tlsConn
	}

	client, err := smtp.NewClient(conn, c.host)
	if err != nil {
		return 0, service.NewError("email_unavailable", "failed to initialize SMTP client", true)
	}
	defer client.Close()

	if err := client.Hello("localhost"); err != nil {
		return 0, classifySMTPError(err)
	}
	if c.tlsMode == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return 0, service.NewError("email_tls_unavailable", "SMTP server does not support STARTTLS", false)
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			return 0, service.NewError("email_tls_failed", "SMTP TLS negotiation failed", false)
		}
	}
	if ok, _ := client.Extension("AUTH"); !ok {
		return 0, service.NewError("email_auth_failed", "SMTP server does not support authentication", false)
	}
	if err := client.Auth(plainAuth{username: c.username, password: c.password}); err != nil {
		return 0, classifyAuthError(err)
	}
	if err := client.Mail(c.from); err != nil {
		return 0, classifySMTPError(err)
	}
	for _, recipient := range message.To {
		if err := client.Rcpt(recipient); err != nil {
			return 0, classifySMTPError(err)
		}
	}
	writer, err := client.Data()
	if err != nil {
		return 0, classifySMTPError(err)
	}
	payload := buildEmailMessage(c.from, c.fromName, message)
	if _, err := writer.Write([]byte(payload)); err != nil {
		return 0, service.NewError("email_send_uncertain", "SMTP message write failed; delivery state is unknown", false)
	}
	if err := writer.Close(); err != nil {
		return 0, service.NewError("email_send_uncertain", "SMTP message acceptance failed; delivery state is unknown", false)
	}
	_ = client.Quit()
	return len(message.To), nil
}

type plainAuth struct {
	username string
	password string
}

func (a plainAuth) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "PLAIN", []byte("\x00" + a.username + "\x00" + a.password), nil
}

func (a plainAuth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, errors.New("unexpected plain auth challenge")
	}
	return nil, nil
}

func classifyTransportError(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return service.NewError("email_timeout", "SMTP connection timed out", true)
	}
	if errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return service.NewError("request_canceled", "request was canceled", false)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return service.NewError("email_timeout", "SMTP connection timed out", true)
	}
	return service.NewError("email_unavailable", "SMTP server is unavailable", true)
}

func classifySMTPError(err error) error {
	var protoErr *textproto.Error
	if errors.As(err, &protoErr) {
		retryable := protoErr.Code >= 400 && protoErr.Code < 500
		if protoErr.Code >= 530 && protoErr.Code <= 538 {
			return service.NewError("email_auth_failed", "SMTP authentication failed", false)
		}
		return service.NewError("email_rejected", fmt.Sprintf("SMTP server rejected the message with status %d", protoErr.Code), retryable)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return service.NewError("email_timeout", "SMTP operation timed out", true)
	}
	return service.NewError("email_unavailable", "SMTP operation failed", true)
}

func classifyAuthError(err error) error {
	var protoErr *textproto.Error
	if errors.As(err, &protoErr) {
		if protoErr.Code >= 400 && protoErr.Code < 500 && protoErr.Code != 535 {
			return service.NewError("email_auth_failed", "SMTP authentication failed", false)
		}
		return service.NewError("email_auth_failed", "SMTP authentication failed", false)
	}
	return service.NewError("email_auth_failed", "SMTP authentication failed", false)
}

func buildEmailMessage(from, fromName string, message domain.EmailMessage) string {
	fromHeader := from
	if strings.TrimSpace(fromName) != "" {
		fromHeader = (&mail.Address{Name: fromName, Address: from}).String()
	}
	var builder strings.Builder
	builder.WriteString("From: " + fromHeader + "\r\n")
	builder.WriteString("To: " + strings.Join(message.To, ", ") + "\r\n")
	builder.WriteString("Subject: " + mime.QEncoding.Encode("UTF-8", message.Subject) + "\r\n")
	builder.WriteString("Date: " + time.Now().UTC().Format(time.RFC1123Z) + "\r\n")
	builder.WriteString("Message-ID: <" + randomMessageID() + "@" + emailDomain(from) + ">\r\n")
	builder.WriteString("MIME-Version: 1.0\r\n")
	builder.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	builder.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
	builder.WriteString(wrapBase64(base64.StdEncoding.EncodeToString([]byte(message.HTML))))
	builder.WriteString("\r\n")
	return builder.String()
}

func wrapBase64(value string) string {
	var builder strings.Builder
	for len(value) > 76 {
		builder.WriteString(value[:76])
		builder.WriteString("\r\n")
		value = value[76:]
	}
	builder.WriteString(value)
	return builder.String()
}

func randomMessageID() string {
	var buf [12]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(buf[:])
}

func emailDomain(address string) string {
	if at := strings.LastIndex(address, "@"); at >= 0 && at+1 < len(address) {
		return address[at+1:]
	}
	return "localhost"
}
