package cloud

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakePortal mimics the WManage login/session dance: JSON for a valid
// session cookie, the HTML login page otherwise.
type fakePortal struct {
	logins  int
	session string
}

func (p *fakePortal) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/WManage/web/login", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.FormValue("account") != "user" || r.FormValue("password") != "pw" {
			w.Write([]byte("<html>login</html>"))
			return
		}
		p.logins++
		p.session = fmt.Sprintf("sess-%d", p.logins)
		http.SetCookie(w, &http.Cookie{Name: "JSESSIONID", Value: p.session, Path: "/"})
		w.WriteHeader(http.StatusFound)
	})
	auth := func(next func(w http.ResponseWriter, r *http.Request)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			ck, err := r.Cookie("JSESSIONID")
			if err != nil || ck.Value != p.session {
				w.Write([]byte("<html>session expired</html>"))
				return
			}
			next(w, r)
		}
	}
	mux.HandleFunc("/WManage/web/config/inverter/list", auth(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"total":1,"rows":[{"serialNum":"44240E0080","datalogSn":"DJ43405160","deviceTypeText":"FlexBOSS21","statusText":"normal","lost":false}]}`)
	}))
	mux.HandleFunc("/WManage/api/inverter/getInverterRuntime", auth(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		fmt.Fprintf(w, `{"success":true,"serialNum":%q,"statusText":"normal","soc":47,"vpv1":2957,"ppv1":670}`, r.FormValue("serialNum"))
	}))
	mux.HandleFunc("/WManage/api/midbox/getMidboxRuntime", auth(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"success":true,"serialNum":"5044850132","statusText":"normal","midboxData":{"gridRmsVolt":2398,"upsRmsVolt":2402}}`)
	}))
	mux.HandleFunc("/WManage/web/maintain/remoteRead/read", auth(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"success":true,"startRegister":21,"FUNC_EPS_EN":true,"FUNC_AC_CHARGE":false}`)
	}))
	return mux
}

func newTestClient(t *testing.T) (*Client, *fakePortal) {
	t.Helper()
	p := &fakePortal{}
	srv := httptest.NewServer(p.handler())
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL, Account: "user", Password: "pw"}, p
}

func TestLoginBadCreds(t *testing.T) {
	c, _ := newTestClient(t)
	c.Password = "wrong"
	if err := c.Login(context.Background()); err == nil {
		t.Fatal("expected login failure")
	}
}

func TestListDevices(t *testing.T) {
	c, _ := newTestClient(t)
	devs, err := c.ListDevices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(devs) != 1 || devs[0].SerialNum != "44240E0080" || devs[0].DeviceTypeText != "FlexBOSS21" {
		t.Fatalf("unexpected devices: %+v", devs)
	}
}

func TestRuntimeAndRaw(t *testing.T) {
	c, _ := newTestClient(t)
	rt, err := c.InverterRuntime(context.Background(), "44240E0080")
	if err != nil {
		t.Fatal(err)
	}
	if rt.SOC != 47 || rt.Vpv1 != 2957 || rt.Ppv1 != 670 {
		t.Fatalf("unexpected runtime: %+v", rt)
	}
	var echo map[string]any
	if err := json.Unmarshal(rt.Raw, &echo); err != nil || echo["serialNum"] != "44240E0080" {
		t.Fatalf("raw not preserved: %v %v", err, echo)
	}
}

func TestReloginOnExpiredSession(t *testing.T) {
	c, p := newTestClient(t)
	if _, err := c.ListDevices(context.Background()); err != nil {
		t.Fatal(err)
	}
	p.session = "invalidated" // server-side expiry
	if _, err := c.ListDevices(context.Background()); err != nil {
		t.Fatalf("expected transparent re-login, got %v", err)
	}
	if p.logins != 2 {
		t.Fatalf("expected 2 logins, got %d", p.logins)
	}
}

func TestWorkingModeFlags(t *testing.T) {
	c, _ := newTestClient(t)
	flags, err := c.WorkingMode(context.Background(), "44240E0080")
	if err != nil {
		t.Fatal(err)
	}
	if on, ok := flags["FUNC_EPS_EN"]; !ok || !on {
		t.Fatalf("FUNC_EPS_EN missing/false: %v", flags)
	}
	if off, ok := flags["FUNC_AC_CHARGE"]; !ok || off {
		t.Fatalf("FUNC_AC_CHARGE missing/true: %v", flags)
	}
	for k := range flags {
		if !strings.HasPrefix(k, "FUNC_") {
			t.Fatalf("non-FUNC key leaked: %s", k)
		}
	}
}

func TestMidboxRuntime(t *testing.T) {
	c, _ := newTestClient(t)
	m, err := c.MidboxRuntime(context.Background(), "5044850132")
	if err != nil {
		t.Fatal(err)
	}
	if m.Data.GridRmsVolt != 2398 {
		t.Fatalf("unexpected midbox: %+v", m)
	}
}
