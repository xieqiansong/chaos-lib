package proxy

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"chaos-go/internal/framework/datacache"
	"chaos-go/internal/framework/memcache"
	"chaos-go/internal/framework/web"
)

const (
	faviconCategory = "favicon"
	faviconTTL      = 7 * 24 * time.Hour
	faviconMemTTL   = 5 * time.Minute
	maxFaviconSize  = 1 << 20
	faviconTimeout  = 5 * time.Second
	faviconBudget   = 15 * time.Second

	browserUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
)

var (
	faviconProxyClient = &http.Client{Timeout: faviconTimeout, CheckRedirect: redirectPolicy}

	faviconDirectTransport = func() *http.Transport {
		t := http.DefaultTransport.(*http.Transport).Clone()
		t.Proxy = nil
		return t
	}()
	faviconDirectClient = &http.Client{Timeout: faviconTimeout, Transport: faviconDirectTransport, CheckRedirect: redirectPolicy}
)

var faviconMemCache = memcache.New(1024, faviconMemTTL)

var safeHostCache = memcache.New(1024, 5*time.Minute)

func redirectPolicy(req *http.Request, via []*http.Request) error {
	const maxRedirects = 5
	if len(via) >= maxRedirects {
		return fmt.Errorf("favicon: 重定向次数超过上限 %d", maxRedirects)
	}
	if !safeHost(req.URL.Host) {
		return fmt.Errorf("favicon: 重定向目标未通过 SSRF 校验 host=%s", req.URL.Host)
	}
	return nil
}

func GetFavicon(c *web.Context, host string) {
	host = normalizeHost(host)
	if host == "" {
		c.Status(http.StatusBadRequest)
		return
	}

	if body, ok := faviconMemCache.Get(faviconCategory, host); ok {
		if len(body) == 0 {
			c.Status(http.StatusNotFound)
			return
		}
		c.Data(http.StatusOK, detectType(body), body)
		return
	}

	if row, err := datacache.Get(faviconCategory, host); err == nil && len(row.Value) > 0 {
		if row.ExpireAt == nil || row.ExpireAt.After(time.Now()) {
			c.Data(http.StatusOK, detectType(row.Value), row.Value)
			faviconMemCache.Set(faviconCategory, host, row.Value)
			return
		}
	}

	if !safeHost(host) {
		c.Status(http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), faviconBudget)
	defer cancel()
	body, ct, err := fetchFavicon(ctx, host)
	if err != nil || len(body) == 0 {

		faviconMemCache.Set(faviconCategory, host, nil)
		c.Status(http.StatusNotFound)
		return
	}

	exp := time.Now().Add(faviconTTL)
	_ = datacache.Set(faviconCategory, host, body, ct, "none", &exp)
	faviconMemCache.Set(faviconCategory, host, body)
	c.Data(http.StatusOK, ct, body)
}

func looksLikeImage(b []byte) bool {
	return sniffImageType(b) != ""
}

func sniffImageType(b []byte) string {
	if len(b) < 4 {
		return ""
	}
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(b, []byte("GIF87a")) || bytes.HasPrefix(b, []byte("GIF89a")):
		return "image/gif"
	case b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return "image/jpeg"
	case bytes.HasPrefix(b, []byte("RIFF")) && len(b) >= 12 && bytes.Equal(b[8:12], []byte("WEBP")):
		return "image/webp"
	case b[0] == 0x00 && b[1] == 0x00 && b[2] == 0x01 && b[3] == 0x00:
		return "image/x-icon"
	case b[0] == 0x42 && b[1] == 0x4D:
		return "image/bmp"
	case isSVG(b):
		return "image/svg+xml"
	}
	return ""
}

func isSVG(b []byte) bool {
	s := bytes.TrimSpace(b)
	if len(s) == 0 {
		return false
	}
	if bytes.HasPrefix(s, []byte("<?xml")) {
		if idx := bytes.Index(s, []byte("?>")); idx >= 0 {
			s = bytes.TrimSpace(s[idx+2:])
		} else {
			s = bytes.TrimSpace(s[5:])
		}
	}
	return bytes.HasPrefix(bytes.ToLower(s), []byte("<svg"))
}

func detectType(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	if t := sniffImageType(body); t != "" {
		return t
	}
	ct := http.DetectContentType(body)
	if ct == "application/octet-stream" {
		return "image/x-icon"
	}
	return ct
}

func normalizeHost(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if p := u.Port(); p != "" {
		host = host + ":" + p
	}
	return host
}

func safeHost(host string) bool {
	h := host
	if hp, _, err := net.SplitHostPort(host); err == nil {
		h = hp
	}
	h = strings.ToLower(strings.TrimSpace(h))
	if h == "" {
		return false
	}

	if v, ok := safeHostCache.Get(faviconCategory, h); ok {
		return len(v) > 0
	}
	ok := lookupHost(h)
	if ok {
		safeHostCache.Set(faviconCategory, h, []byte{1})
	} else {
		safeHostCache.Set(faviconCategory, h, nil)
	}
	return ok
}

func lookupHost(h string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, h)
	return err == nil && len(addrs) > 0
}
