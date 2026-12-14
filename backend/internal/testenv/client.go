package testenv

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"testing"
)

// Client is one "browser": its own cookie jar, talking to a Server. State
// changing requests carry the CSRF header like the real frontend does, unless
// the *NoCSRF variants are used.
type Client struct {
	t    *testing.T
	base *url.URL
	http *http.Client
}

// NewClient returns a fresh browser with an empty cookie jar.
func (s *Server) NewClient(t *testing.T) *Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	return &Client{t: t, base: u, http: &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Response is a fully-read HTTP response.
type Response struct {
	t      *testing.T
	Status int
	Header http.Header
	Body   []byte
}

// JSON decodes the body into v.
func (r *Response) JSON(v any) {
	r.t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		r.t.Fatalf("response body is not the expected JSON (%v): %s", err, r.Body)
	}
}

// ErrorCode returns error.code of the unified error format ("" if absent).
func (r *Response) ErrorCode() string {
	var e struct{ Error struct{ Code string } }
	_ = json.Unmarshal(r.Body, &e)
	return e.Error.Code
}

func (c *Client) do(method, path string, body any, csrf bool) *Response {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base.String()+path, rd)
	if err != nil {
		c.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if csrf && method != http.MethodGet {
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return &Response{t: c.t, Status: resp.StatusCode, Header: resp.Header, Body: data}
}

func (c *Client) Get(path string) *Response { c.t.Helper(); return c.do("GET", path, nil, true) }
func (c *Client) Post(path string, body any) *Response {
	c.t.Helper()
	return c.do("POST", path, body, true)
}
func (c *Client) Put(path string, body any) *Response {
	c.t.Helper()
	return c.do("PUT", path, body, true)
}
func (c *Client) Delete(path string) *Response { c.t.Helper(); return c.do("DELETE", path, nil, true) }

// PostNoCSRF sends a state-changing request without the CSRF header.
func (c *Client) PostNoCSRF(path string, body any) *Response {
	c.t.Helper()
	return c.do("POST", path, body, false)
}

// Cookie returns the value of the named cookie in this browser's jar ("" if none).
func (c *Client) Cookie(name string) string {
	for _, ck := range c.http.Jar.Cookies(c.base) {
		if ck.Name == name {
			return ck.Value
		}
	}
	return ""
}

// SetCookie plants a cookie, e.g. to replay a stolen/old session cookie.
func (c *Client) SetCookie(name, value string) {
	c.http.Jar.SetCookies(c.base, []*http.Cookie{{Name: name, Value: value, Path: "/"}})
}

// NewClientFromIP is like NewClient but connects from the given local loopback
// address (e.g. 127.0.0.2), so the server sees a different client IP. Linux only
// (the whole 127.0.0.0/8 range is loopback); the test is skipped elsewhere.
func (s *Server) NewClientFromIP(t *testing.T, ip string) *Client {
	t.Helper()
	c := s.NewClient(t)
	dialer := &net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(ip)}}
	c.http.Transport = &http.Transport{DialContext: dialer.DialContext, DisableKeepAlives: true}
	if conn, err := dialer.Dial("tcp", c.base.Host); err != nil {
		t.Skipf("cannot connect from %s on this platform: %v", ip, err)
	} else {
		conn.Close()
	}
	return c
}

func (c *Client) Patch(path string, body any) *Response {
	c.t.Helper()
	return c.do("PATCH", path, body, true)
}

func (c *Client) PatchNoCSRF(path string, body any) *Response {
	c.t.Helper()
	return c.do("PATCH", path, body, false)
}

func (c *Client) DeleteNoCSRF(path string) *Response {
	c.t.Helper()
	return c.do("DELETE", path, nil, false)
}

// DeleteWithBody is a DELETE request that carries a JSON body.
func (c *Client) DeleteWithBody(path string, body any) *Response {
	c.t.Helper()
	return c.do("DELETE", path, body, true)
}

// DeleteWithBodyNoCSRF is DeleteWithBody without the CSRF header.
func (c *Client) DeleteWithBodyNoCSRF(path string, body any) *Response {
	c.t.Helper()
	return c.do("DELETE", path, body, false)
}
