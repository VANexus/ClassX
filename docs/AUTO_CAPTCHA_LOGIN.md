# 自动识别验证码登录

本部署在原有「人工输入验证码」之外增加了自动验证码识别。仍保留人工输入作为兜底。

## 使用

1. 打开 `/login`，在「教务账号登录」填写学号和教务密码。
2. 验证码输入框保持为空，点击「登录教务系统（留空自动识别验证码）」。
3. 后端自动拉新验证码、识别、提交登录；失败时自动换一张图重试，最多 6 次。
4. 若人工填写了验证码，则走原来的手动登录，不调用 OCR。

已登录用户也可在 `/connect` 使用相同方式重新登录并开启保活；填写验证码时仍为手动。

## API

- `POST /api/auth/jwxt-login`：`captcha` 为空或 `autoCaptcha:true` 时启用 OCR 自动重试。
- `POST /api/jwxt/login`：同上（需要 SOCL-X 登录态）。
- 成功响应新增 `autoCaptcha`、`captchaAttempts`；不返回验证码文本或凭据。
- OCR 未配置时返回 HTTP503 和明确错误；账号密码错误直接终止，不进行无意义验证码重试。

## 后台自动重登

`KeepAlive` 原有心跳先检查会话。如果发现会话失效，且该账号数据库内已有加密密码、OCR 已配置，则自动执行一轮有界 OCR 登录（最多 4 次）；成功后重新加密保存新 JSESSIONID、更新验证时间并继续保活，失败才标记过期。日志只记录账号UUID、尝试次数、OCR耗时/总耗时，不记录密码、Cookie、验证码文本。

## 部署配置

- `GDUFE_OCR_PYTHON=/home/socl/socl-x/.ocr-venv/bin/python`
- `GDUFE_OCR_TIMEOUT_MS=6000`（可选，500–30000ms，默认6000）
- `.ocr-venv` 是独立 virtualenv：`ddddocr` + `onnxruntime==1.23.2`。OCR 子进程只通过 stdin 接收 JPEG，stdout 只返回识别文本；不使用网络API。

## 验证与限制

- `internal/jwxt/auto_login_test.go`：验证码输出规范化、拒绝非法识别结果、未配置OCR的明确错误。
- 每次重试都重新 GET 验证码，使用新 `JSESSIONID`，避免重复使用绑定旧会话的图片。
- OCR 有误识别概率，所以每次错误都会换图重试，并限制总尝试次数；不会无限重试。
- 登录成功仍以教务返回302 `xsMain` 为准；会话/选课上下文由后续动态 `PrepareSubmission`/`SyncCourses` 流程建立，不把验证码登录等同于选课成功。
- 此功能只解决「自动读验证码并登录」，不改变原有选课批次、协议或时钟逻辑。
