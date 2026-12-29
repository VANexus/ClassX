package jwxt

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// ErrOCRNotConfigured is returned when automatic captcha recognition is
// requested but no OCR interpreter has been configured for this deployment.
var ErrOCRNotConfigured = errors.New("自动验证码识别未配置")

// AutoLoginResult describes a successful automatic captcha login. The raw
// captcha text is intentionally never returned or logged.
type AutoLoginResult struct {
	Cookie      string
	Attempts    int
	OCRMillis   int64
	TotalMillis int64
}

const ocrPythonScript = `import sys
try:
    import ddddocr
    data = sys.stdin.buffer.read()
    if not data:
        raise ValueError("empty captcha image")
    text = ddddocr.DdddOcr(show_ad=False).classification(data)
    sys.stdout.write(str(text or "").strip())
except Exception as exc:
    sys.stderr.write(type(exc).__name__ + ": " + str(exc))
    sys.exit(1)
`

var captchaCodeRe = regexp.MustCompile(`^[A-Za-z0-9]{3,8}$`)

// NormalizeCaptchaCode keeps OCR output deterministic and rejects obvious
// garbage before spending a login attempt on it.
func NormalizeCaptchaCode(raw string) (string, error) {
	code := strings.TrimSpace(raw)
	if !captchaCodeRe.MatchString(code) {
		return "", fmt.Errorf("验证码识别结果格式异常")
	}
	return code, nil
}

func (c *Client) recognizeCaptcha(ctx context.Context, image []byte) (string, error) {
	if c.ocrPython == "" {
		return "", ErrOCRNotConfigured
	}
	if len(image) < 200 {
		return "", errors.New("验证码图片为空或过小")
	}
	ocrCtx, cancel := context.WithTimeout(ctx, c.ocrTimeout)
	defer cancel()
	cmd := exec.CommandContext(ocrCtx, c.ocrPython, "-c", ocrPythonScript)
	cmd.Stdin = bytes.NewReader(image)
	cmd.Env = append(os.Environ(), "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(ocrCtx.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf("验证码识别超时(%s)", c.ocrTimeout)
		}
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 180 {
			msg = msg[:180]
		}
		return "", fmt.Errorf("验证码识别进程失败: %s", msg)
	}
	return NormalizeCaptchaCode(stdout.String())
}

// AutoLogin performs a bounded captcha OCR + login loop. Every attempt uses a
// brand-new captcha session because a caption is bound to its JSESSIONID.
// Credential errors stop immediately; captcha/OCR/transient errors retry.
func (c *Client) AutoLogin(ctx context.Context, studentNo, password string, maxAttempts int) (*AutoLoginResult, error) {
	if c.ocrPython == "" {
		return nil, ErrOCRNotConfigured
	}
	studentNo = strings.TrimSpace(studentNo)
	if studentNo == "" || password == "" {
		return nil, errors.New("学号和密码不能为空")
	}
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	if maxAttempts > 10 {
		maxAttempts = 10
	}
	started := time.Now()
	var lastErr error
	var totalOCR int64
	attemptsMade := 0
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			lastErr = err
			break
		}
		attemptsMade++
		tempSess, img, _, err := c.FetchCaptcha(ctx)
		if err != nil {
			lastErr = fmt.Errorf("拉取验证码失败: %w", err)
		} else {
			ocrStart := time.Now()
			code, ocrErr := c.recognizeCaptcha(ctx, img)
			ocrMs := time.Since(ocrStart).Milliseconds()
			totalOCR += ocrMs
			if ocrErr != nil || code == "" {
				if ocrErr == nil {
					ocrErr = errors.New("验证码识别结果为空")
				}
				lastErr = ocrErr
			} else {
				cookie, loginErr := c.Login(ctx, tempSess, studentNo, password, code)
				if loginErr == nil {
					return &AutoLoginResult{
						Cookie:      cookie,
						Attempts:    attempt,
						OCRMillis:   totalOCR,
						TotalMillis: time.Since(started).Milliseconds(),
					}, nil
				}
				lastErr = loginErr
				if errors.Is(loginErr, ErrCredentials) || errors.Is(loginErr, ErrLoginBlocked) {
					break
				}
			}
		}
		if attempt < maxAttempts {
			select {
			case <-ctx.Done():
				lastErr = ctx.Err()
				attempt = maxAttempts
			case <-time.After(120 * time.Millisecond):
			}
		}
	}
	if lastErr == nil {
		lastErr = errors.New("未知错误")
	}
	return nil, fmt.Errorf("自动登录失败（已尝试%d次）: %w", attemptsMade, lastErr)
}

// AutoLoginConfigured reports whether an OCR interpreter path is configured.
func (c *Client) AutoLoginConfigured() bool { return c.ocrPython != "" }
