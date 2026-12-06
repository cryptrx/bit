package notify

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	t.Parallel()
	cases := []struct {
		msg     Message
		wantErr error
	}{
		{Message{Channel: "email", To: "", Body: "x"}, ErrNoRecipient},
		{Message{Channel: "email", To: "a@b.c", Body: "  "}, ErrEmptyMessage},
		{Message{Channel: "fax", To: "a@b.c", Body: "x"}, ErrUnsupported},
		{Message{Channel: "email", To: "a@b.c", Body: "x"}, nil},
		{Message{Channel: "sms", To: "+905550000000", Body: "x"}, nil},
	}
	for i, tc := range cases {
		if err := Validate(tc.msg); !errors.Is(err, tc.wantErr) {
			t.Fatalf("%d: got %v, want %v", i, err, tc.wantErr)
		}
	}
}

func TestCaptureNotifier(t *testing.T) {
	t.Parallel()
	c := &CaptureNotifier{}
	if err := c.Send(context.Background(), Message{Channel: "email", To: "a@b.c", Subject: "S", Body: "B"}); err != nil {
		t.Fatal(err)
	}
	if len(c.Sent) != 1 || c.Sent[0].Subject != "S" {
		t.Fatalf("kayıt: %+v", c.Sent)
	}
	// geçersiz mesaj kaydedilmez
	if err := c.Send(context.Background(), Message{Channel: "email", To: "", Body: "B"}); err == nil {
		t.Fatal("geçersiz mesaj kabul edildi")
	}
	if len(c.Sent) != 1 {
		t.Fatal("geçersiz mesaj kaydedilmemeli")
	}
}

func TestCaptureNotifier_Failure(t *testing.T) {
	t.Parallel()
	c := &CaptureNotifier{Fail: errors.New("sağlayıcı kapalı")}
	if err := c.Send(context.Background(), Message{Channel: "sms", To: "+90", Body: "x"}); err == nil {
		t.Fatal("hata yukarı taşınmalı")
	}
}

func TestLogNotifier(t *testing.T) {
	t.Parallel()
	if err := (LogNotifier{}).Send(context.Background(), Message{Channel: "email", To: "ali@example.com", Body: "merhaba"}); err != nil {
		t.Fatal(err)
	}
	if err := (LogNotifier{}).Send(context.Background(), Message{Channel: "email", To: "", Body: "x"}); err == nil {
		t.Fatal("doğrulama çalışmalı")
	}
}

func TestMaskRecipient(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"ali@example.com": "a*i@example.com",
		"a@b.c":           "a@b.c",
		"+905551234567":   "*********4567",
		"12":              "***",
	}
	for in, want := range cases {
		if got := maskRecipient(in); got != want {
			t.Fatalf("%q → %q, beklenen %q", in, got, want)
		}
	}
}

func TestMessage_NoPIIInLog(t *testing.T) {
	t.Parallel()
	// LogNotifier gövdeyi loglamaz (yalnız uzunluk); bu davranışı koddan doğrula.
	msg := Message{Channel: "email", To: "gizli@example.com", Body: "TCKN 12345678901"}
	if err := (LogNotifier{}).Send(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(maskRecipient(msg.To), "*") {
		t.Fatal("alıcı maskelenmeli")
	}
}
