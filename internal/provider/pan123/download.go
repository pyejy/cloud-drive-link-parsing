package pan123

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"

	"pandl/internal/account"
	"pandl/internal/engine"
	"pandl/internal/share"
)

// taskSource 是保存在下载任务里的信息。
type taskSource struct {
	ShareKey  string `json:"shareKey"`
	SharePwd  string `json:"sharePwd,omitempty"`
	FileID    int64  `json:"fileId"`
	Etag      string `json:"etag"`
	S3KeyFlag string `json:"s3KeyFlag"`
	Size      int64  `json:"size"`
	Name      string `json:"name"`
}

// Resolver 实现 queue.Resolver：用登录令牌获取分享文件的下载地址（不需要转存）。
type Resolver struct {
	client     *http.Client
	noRedirect *http.Client
	accounts   *account.Store
}

// NewResolver 创建 123云盘下载地址解析器。
func NewResolver(client *http.Client, accounts *account.Store) *Resolver {
	nr := *client
	nr.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Resolver{client: client, noRedirect: &nr, accounts: accounts}
}

var md5Re = regexp.MustCompile(`^[0-9a-fA-F]{32}$`)

// Resolve 获取下载地址。
func (r *Resolver) Resolve(ctx context.Context, raw json.RawMessage, refresh bool) (*engine.Source, error) {
	var ts taskSource
	if err := json.Unmarshal(raw, &ts); err != nil {
		return nil, engine.Permanent(fmt.Errorf("任务数据损坏：%w", err))
	}
	acc, ok := r.accounts.Get(share.Pan123)
	if !ok || acc.Token == "" {
		return nil, engine.Permanent(errors.New(needLoginNote))
	}
	var wrapped string
	var err error
	if owner := ownerUID(ts.S3KeyFlag); owner != "" && owner == acc.UID {
		// 分享里的文件就在自己的网盘里：按“下载自己的文件”处理，不消耗分享提取流量
		wrapped, err = r.downloadInfo(ctx, "/file/download_info", map[string]any{
			"driveId": 0, "etag": ts.Etag, "fileId": ts.FileID, "fileName": ts.Name,
			"s3keyFlag": ts.S3KeyFlag, "size": ts.Size, "type": 0,
		}, acc.Token)
	} else {
		wrapped, err = r.downloadInfo(ctx, "/share/download/info", map[string]any{
			"shareKey": ts.ShareKey, "SharePwd": ts.SharePwd, "etag": ts.Etag,
			"fileId": ts.FileID, "s3keyFlag": ts.S3KeyFlag, "size": ts.Size,
		}, acc.Token)
	}
	if err != nil {
		return nil, err
	}
	link, err := r.follow(ctx, unwrapParams(wrapped))
	if err != nil {
		return nil, err
	}
	lu, err := url.Parse(link)
	if err != nil {
		return nil, fmt.Errorf("下载地址格式不对：%w", err)
	}
	h := http.Header{}
	h.Set("User-Agent", ua)
	h.Set("Referer", lu.Scheme+"://"+lu.Host+"/")
	src := &engine.Source{URL: link, Header: h, Size: ts.Size, FileName: ts.Name}
	if md5Re.MatchString(ts.Etag) {
		want := strings.ToLower(ts.Etag)
		src.Verify = func(ctx context.Context, p string) error { return verifyMD5(ctx, p, want) }
	}
	return src, nil
}

// 123 的错误码说明（补充接口返回文字不够清楚的情况）。
var codeHints = map[int]string{
	5113: "123 规定下载别人的分享会消耗分享者的「提取流量包」，分享者的流量不够了。" +
		"可以先在 123云盘 App 或网页里把文件「保存到我的网盘」再下载（免费用户每月有 10GB 网盘下载流量）；" +
		"软件将在后续版本自动完成“临时转存 → 下载 → 自动删除”",
}

// downloadInfo 调用获取下载地址的接口，返回（可能包了一层的）下载地址。
func (r *Resolver) downloadInfo(ctx context.Context, path string, body map[string]any, token string) (string, error) {
	res, err := call(ctx, r.client, http.MethodPost, apiBase+path, body, token)
	if err != nil {
		return "", err
	}
	switch res.Code {
	case 0:
	case 401:
		return "", engine.Permanent(fmt.Errorf("123云盘%w", account.ErrExpired))
	default:
		// 例如流量不足、需要会员、文件被删除等，重试没用
		msg := fmt.Sprintf("123云盘：%s（%d）", res.Message, res.Code)
		if hint := codeHints[res.Code]; hint != "" {
			msg += "。" + hint
		}
		return "", engine.Permanent(errors.New(msg))
	}
	var d map[string]any
	if err := json.Unmarshal(res.Data, &d); err != nil {
		return "", errors.New("123云盘没有返回下载地址")
	}
	for k, v := range d { // 两个接口的字段名大小写不同：DownloadURL / DownloadUrl
		if s, ok := v.(string); ok && strings.EqualFold(k, "DownloadURL") && s != "" {
			return s, nil
		}
	}
	return "", errors.New("123云盘没有返回下载地址")
}

// ownerUID 从 S3KeyFlag（形如 “1000000001-0”）里取出文件所有者的用户 ID。
func ownerUID(s3KeyFlag string) string {
	uid, _, ok := strings.Cut(s3KeyFlag, "-")
	if !ok {
		return ""
	}
	return uid
}

// unwrapParams：下载地址里的 params 参数是 base64 编码的真实地址。
func unwrapParams(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	p := u.Query().Get("params")
	if p == "" {
		return raw
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(p); err == nil {
			if nu, err := url.Parse(string(b)); err == nil && nu.Scheme != "" && nu.Host != "" {
				return nu.String()
			}
		}
	}
	return raw
}

// follow 请求一次下载地址（不跟随跳转），拿到 CDN 的最终地址。
func (r *Resolver) follow(ctx context.Context, link string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Referer", referer)
	resp, err := r.noRedirect.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		loc, err := resp.Location()
		if err != nil {
			return "", errors.New("123云盘下载跳转地址无效")
		}
		return loc.String(), nil
	case resp.StatusCode < 300:
		ct, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
		if ct != "application/json" && ct != "text/json" {
			return link, nil // 这个地址本身就是文件
		}
		var j struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Data    struct {
				RedirectURL string `json:"redirect_url"`
			} `json:"data"`
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if json.Unmarshal(body, &j) != nil || j.Data.RedirectURL == "" {
			if j.Message != "" {
				return "", engine.Permanent(fmt.Errorf("123云盘：%s", j.Message))
			}
			return "", errors.New("123云盘没有返回最终下载地址")
		}
		return j.Data.RedirectURL, nil
	default:
		return "", &engine.HTTPError{Code: resp.StatusCode, Status: resp.Status}
	}
}

// verifyMD5 校验下载的文件和 123 记录的 MD5（Etag）是否一致。
func verifyMD5(ctx context.Context, path, want string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := md5.New()
	buf := make([]byte, 1<<20)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n, err := f.Read(buf)
		h.Write(buf[:n])
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return fmt.Errorf("MD5 不一致（%s ≠ %s）", got, want)
	}
	return nil
}
