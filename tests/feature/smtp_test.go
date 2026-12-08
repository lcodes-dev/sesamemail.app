package feature_test

import (
	"bufio"
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"

	"app/mails"
	"app/tests"
)

// smtpServer accepts one message and hands back what the client said.
func smtpServer(t *testing.T) (int, <-chan string) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	check(err)
	t.Cleanup(func() { listener.Close() })
	transcript := make(chan string, 1)

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		var said strings.Builder
		inData := false
		fmt.Fprint(conn, "220 fake\r\n")
		for lines := bufio.NewScanner(conn); lines.Scan(); {
			line := lines.Text()
			said.WriteString(line + "\n")
			switch {
			case inData && line == ".":
				fmt.Fprint(conn, "250 queued\r\n")
				inData = false
			case inData:
			case line == "DATA":
				fmt.Fprint(conn, "354 go ahead\r\n")
				inData = true
			case line == "QUIT":
				fmt.Fprint(conn, "221 bye\r\n")
				transcript <- said.String()
				return
			default:
				fmt.Fprint(conn, "250 ok\r\n")
			}
		}
	}()

	return listener.Addr().(*net.TCPAddr).Port, transcript
}

func TestSesameMailGoesOutOverSMTP(t *testing.T) {
	port, transcript := smtpServer(t)
	client := tests.New(t, laraveltest.Env(map[string]string{
		"MAIL_MAILER":       "smtp",
		"MAIL_PORT":         strconv.Itoa(port),
		"MAIL_FROM_ADDRESS": "noreply@sesame.test",
	}))

	check(mail.To(mail.Address{Email: "ada@acme.test"}).
		Send(client.Context(), mails.ResetPassword{Name: "Ada", URL: "https://sesame.test/reset"}))

	said := <-transcript
	for _, want := range []string{"MAIL FROM:<noreply@sesame.test>", "RCPT TO:<ada@acme.test>", "https://sesame.test/reset"} {
		if !strings.Contains(said, want) {
			t.Errorf("the SMTP session lacks %q:\n%s", want, said)
		}
	}
}
