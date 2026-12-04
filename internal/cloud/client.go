// Package cloud is a read-only client for the EG4 monitor portal
// (monitor.eg4electronics.com, a LuxPower "WManage" deployment). It is the
// fallback path when the dongle's plain tcp/8000 interface is unavailable
// (newer encrypted dongle firmware).
//
// Session state lives only in memory (cookie jar); credentials come from the
// caller and are never written to disk. Only read endpoints are implemented:
// remoteRead/read asks the server to poll the inverter but changes nothing.
package cloud

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

const DefaultBaseURL = "https://monitor.eg4electronics.com"

type Client struct {
	BaseURL  string // defaults to DefaultBaseURL
	Account  string
	Password string
	HTTP     *http.Client // optional; a jar is installed if missing

	loggedIn bool
}

func (c *Client) base() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return DefaultBaseURL
}

func (c *Client) http() *http.Client {
	if c.HTTP == nil {
		jar, _ := cookiejar.New(nil)
		c.HTTP = &http.Client{
			Timeout: 30 * time.Second,
			Jar:     jar,
			// The portal answers login with a 302; we only need the cookie.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	if c.HTTP.Jar == nil {
		jar, _ := cookiejar.New(nil)
		c.HTTP.Jar = jar
	}
	return c.HTTP
}

// Login authenticates and stores the session cookie in the jar.
func (c *Client) Login(ctx context.Context) error {
	if c.Account == "" || c.Password == "" {
		return fmt.Errorf("cloud: account and password are required")
	}
	form := url.Values{"account": {c.Account}, "password": {c.Password}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.base()+"/WManage/web/login", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http().Do(req)
	if err != nil {
		return fmt.Errorf("cloud login: %w", err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	for _, ck := range c.http().Jar.Cookies(req.URL) {
		if ck.Name == "JSESSIONID" && ck.Value != "" {
			c.loggedIn = true
			return nil
		}
	}
	return fmt.Errorf("cloud login: no session cookie (status %d) — check credentials", resp.StatusCode)
}

// post sends a form POST to a WManage path and decodes the JSON response into
// out. An HTML response means the session expired (the portal serves the
// login page instead of JSON); it retries once after re-login.
func (c *Client) post(ctx context.Context, path string, form url.Values, out any) error {
	if !c.loggedIn {
		if err := c.Login(ctx); err != nil {
			return err
		}
	}
	body, err := c.postOnce(ctx, path, form)
	if err == errSessionExpired {
		c.loggedIn = false
		if err = c.Login(ctx); err != nil {
			return err
		}
		body, err = c.postOnce(ctx, path, form)
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("cloud %s: bad JSON: %w", path, err)
	}
	return nil
}

var errSessionExpired = fmt.Errorf("cloud: session expired")

func (c *Client) postOnce(ctx context.Context, path string, form url.Values) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.base()+path, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, fmt.Errorf("cloud %s: %w", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(string(body))
	if resp.StatusCode >= 300 || strings.HasPrefix(trimmed, "<") {
		if resp.StatusCode == http.StatusFound || strings.HasPrefix(trimmed, "<") {
			return nil, errSessionExpired
		}
		return nil, fmt.Errorf("cloud %s: status %d", path, resp.StatusCode)
	}
	return body, nil
}

// ListDevices returns every inverter/midbox visible to the account.
func (c *Client) ListDevices(ctx context.Context) ([]Device, error) {
	var out struct {
		Total int      `json:"total"`
		Rows  []Device `json:"rows"`
	}
	form := url.Values{"page": {"1"}, "rows": {"50"}}
	if err := c.post(ctx, "/WManage/web/config/inverter/list", form, &out); err != nil {
		return nil, err
	}
	return out.Rows, nil
}

// InverterRuntime returns the live electrical snapshot for an inverter
// (FlexBoss21 et al). Raw carries the full server response.
func (c *Client) InverterRuntime(ctx context.Context, serial string) (*Runtime, error) {
	var rt Runtime
	if err := c.apiCall(ctx, "/WManage/api/inverter/getInverterRuntime", serial, &rt); err != nil {
		return nil, err
	}
	return &rt, nil
}

// InverterEnergy returns daily/lifetime energy counters and SoC.
func (c *Client) InverterEnergy(ctx context.Context, serial string) (*Energy, error) {
	var e Energy
	if err := c.apiCall(ctx, "/WManage/api/inverter/getInverterEnergyInfo", serial, &e); err != nil {
		return nil, err
	}
	return &e, nil
}

// MidboxRuntime returns the GridBoss (midbox) live snapshot.
func (c *Client) MidboxRuntime(ctx context.Context, serial string) (*MidboxRuntime, error) {
	var m MidboxRuntime
	if err := c.apiCall(ctx, "/WManage/api/midbox/getMidboxRuntime", serial, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func (c *Client) apiCall(ctx context.Context, path, serial string, out interface{ setRaw(json.RawMessage) }) error {
	var raw json.RawMessage
	if err := c.post(ctx, path, url.Values{"serialNum": {serial}}, &raw); err != nil {
		return err
	}
	var probe struct {
		Success bool   `json:"success"`
		Msg     string `json:"msg"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return fmt.Errorf("cloud %s: bad JSON: %w", path, err)
	}
	if !probe.Success {
		return fmt.Errorf("cloud %s: server said success=false%s", path, msgSuffix(probe.Msg))
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("cloud %s: bad JSON: %w", path, err)
	}
	out.setRaw(raw)
	return nil
}

func msgSuffix(msg string) string {
	if msg == "" {
		return ""
	}
	return ": " + msg
}

// ReadHold asks the server to read hold registers from the inverter
// (web/maintain/remoteRead). Register 21 carries the working-mode FUNC_*
// bits, which the server decodes into the response. Read-only.
func (c *Client) ReadHold(ctx context.Context, serial string, start, count int) (map[string]any, error) {
	form := url.Values{
		"inverterSn":    {serial},
		"startRegister": {fmt.Sprint(start)},
		"pointNumber":   {fmt.Sprint(count)},
	}
	var out map[string]any
	if err := c.post(ctx, "/WManage/web/maintain/remoteRead/read", form, &out); err != nil {
		return nil, err
	}
	if ok, _ := out["success"].(bool); !ok {
		msg, _ := out["msg"].(string)
		return nil, fmt.Errorf("cloud remoteRead: server said success=false%s", msgSuffix(msg))
	}
	return out, nil
}

// WorkingMode reads hold register 21 and returns just the FUNC_* flags.
func (c *Client) WorkingMode(ctx context.Context, serial string) (map[string]bool, error) {
	out, err := c.ReadHold(ctx, serial, 21, 1)
	if err != nil {
		return nil, err
	}
	flags := map[string]bool{}
	for k, v := range out {
		if b, ok := v.(bool); ok && strings.HasPrefix(k, "FUNC_") {
			flags[k] = b
		}
	}
	return flags, nil
}
