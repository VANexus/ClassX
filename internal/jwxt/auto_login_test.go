package jwxt

import "testing"

func TestNormalizeCaptchaCode(t *testing.T) {
	good := []string{"ab12", " A7x9 ", "Xy3Q\n"}
	for _, raw := range good {
		got, err := NormalizeCaptchaCode(raw)
		if err != nil || got == "" {
			t.Fatalf("expected %q to be accepted, got %q err=%v", raw, got, err)
		}
	}
	bad := []string{"", "  ", "ab", "too-long-code", "中文", "ab 12", "ab;rm"}
	for _, raw := range bad {
		if got, err := NormalizeCaptchaCode(raw); err == nil {
			t.Fatalf("expected %q rejected, got %q", raw, got)
		}
	}
}

func TestAutoLoginRequiresConfiguration(t *testing.T) {
	c := NewClient("http://127.0.0.1:1/jsxsd")
	c.ocrPython = ""
	if c.AutoLoginConfigured() {
		t.Fatal("empty python path must not be treated as configured")
	}
	if _, err := c.AutoLogin(t.Context(), "student", "secret", 1); err != ErrOCRNotConfigured {
		t.Fatalf("want ErrOCRNotConfigured, got %v", err)
	}
}
