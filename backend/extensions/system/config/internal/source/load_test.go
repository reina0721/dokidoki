package source

import (
	"context"
	"errors"
	"os"
	"testing"
)

func TestWindowsEmptyOverrideAndSenderAliases(t *testing.T) {
	values := merge(map[string]string{"SERVER_PORT": "9999", "SMTP_USER_NAME": "file"}, []string{"server_port=", "smtp_user_name=export", "SITE_EMAIL_SENDER_ADDRESS=sender@example.test"}, true)
	if values["SERVER_PORT"] != "" || values["SMTP_USER_NAME"] != "export" || values["DOKIDOKI_EMAIL_SENDER_ADDRESS"] != "sender@example.test" {
		t.Fatal("Windows precedence or sender alias differs")
	}
	for _, test := range []struct {
		pairs []string
		want  string
	}{
		{[]string{"SITE_EMAIL_SENDER_ADDRESS=x", "SECOND_EMAIL_SENDER_ADDRESS=y"}, ""},
		{[]string{"SITE_EMAIL_SENDER_ADDRESS=x", "SECOND_EMAIL_SENDER_ADDRESS=x"}, "x"},
		{[]string{"DOKIDOKI_EMAIL_SENDER_ADDRESS=explicit", "SITE_EMAIL_SENDER_ADDRESS=x"}, "explicit"},
	} {
		if got := merge(nil, test.pairs, false)["DOKIDOKI_EMAIL_SENDER_ADDRESS"]; got != test.want {
			t.Fatalf("sender resolution %q", got)
		}
	}
}
func TestUnreadableDotenvRedactsContents(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile(".env", []byte("UNFINISHED='private material"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(context.Background()); err == nil || err.Error() != "unable to read .env" {
		t.Fatalf("dotenv error %v", err)
	}
}

func TestCanceledReadTakesPrecedenceOverMalformedDotenv(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile(".env", []byte("BROKEN='unclosed"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Read(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled input snapshot: %v", err)
	}
}
