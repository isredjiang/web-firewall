package firewalld

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gcfg"
	backend "server/internal/firewalld"
)

type fakeFirewall struct {
	runtime, permanent         map[string]backend.Port
	runtimeRich, permanentRich map[string]map[string]bool
}
type fakePolicy struct{ runtime, permanent backend.PolicyState }

func (f *fakePolicy) ReadPolicy(_ context.Context, permanent bool) (backend.PolicyState, error) {
	if permanent {
		return f.permanent, nil
	}
	return f.runtime, nil
}
func (f *fakePolicy) CreatePolicy(_ context.Context, rules []string) error {
	f.permanent = backend.PolicyState{Exists: true, Ingress: []string{"HOST"}, Egress: []string{"ANY"}, Target: "CONTINUE", Rules: append([]string{}, rules...)}
	return nil
}
func (f *fakePolicy) WritePolicyRules(_ context.Context, permanent bool, rules []string) error {
	if permanent {
		f.permanent.Rules = append([]string{}, rules...)
	} else {
		f.runtime.Rules = append([]string{}, rules...)
	}
	return nil
}

func (f *fakeFirewall) Zones(context.Context) ([]string, string, error) {
	return []string{"public"}, "public", nil
}
func (f *fakeFirewall) RichRules(_ context.Context, zone string, permanent bool) ([]string, error) {
	data := f.runtimeRich
	if permanent {
		data = f.permanentRich
	}
	out := []string{}
	for rule := range data[zone] {
		out = append(out, rule)
	}
	return out, nil
}
func (f *fakeFirewall) ChangeRich(_ context.Context, zone, rule string, permanent, add bool) error {
	data := f.runtimeRich
	if permanent {
		data = f.permanentRich
	}
	if data[zone] == nil {
		data[zone] = map[string]bool{}
	}
	if add {
		data[zone][rule] = true
	} else {
		delete(data[zone], rule)
	}
	return nil
}
func (f *fakeFirewall) Ports(_ context.Context, zone string, permanent bool) ([]backend.Port, error) {
	data := f.runtime
	if permanent {
		data = f.permanent
	}
	out := []backend.Port{}
	for _, p := range data {
		if p.Zone == zone {
			out = append(out, p)
		}
	}
	return out, nil
}
func (f *fakeFirewall) Change(_ context.Context, p backend.Port, permanent, add bool) error {
	data := f.runtime
	if permanent {
		data = f.permanent
	}
	k := p.Zone + "/" + p.Protocol + "/" + p.Port
	if add {
		data[k] = p
	} else {
		delete(data, k)
	}
	return nil
}

func TestHTTPPortAndGroupFlow(t *testing.T) {
	adapter, err := gcfg.NewAdapterContent(`{}`)
	if err != nil {
		t.Fatal(err)
	}
	g.Cfg().SetAdapter(adapter)
	p := backend.Port{Zone: "public", Port: "80", Protocol: "tcp"}
	f := &fakeFirewall{runtime: map[string]backend.Port{"public/tcp/80": p}, permanent: map[string]backend.Port{"public/tcp/80": p}, runtimeRich: map[string]map[string]bool{}, permanentRich: map[string]map[string]bool{}}
	reloads := 0
	policy := &fakePolicy{}
	c := &Controller{manager: backend.NewManager(f, backend.NewGroups(filepath.Join(t.TempDir(), "groups.json"))), outbound: backend.NewOutboundManager(policy), reload: func(context.Context) error {
		reloads++
		policy.runtime = policy.permanent
		policy.runtime.Rules = append([]string{}, policy.permanent.Rules...)
		return nil
	}}
	s := g.Server("firewalld-api-test")
	s.SetAddr("127.0.0.1:0")
	s.SetDumpRouterMap(false)
	s.Group("/api/v1/firewalld", func(group *ghttp.RouterGroup) { group.Middleware(ghttp.MiddlewareHandlerResponse); group.Bind(c) })
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Shutdown()
	base := fmt.Sprintf("http://127.0.0.1:%d/api/v1/firewalld", s.GetListenedPort())
	call := func(method, path, body string) map[string]json.RawMessage {
		t.Helper()
		req, err := http.NewRequest(method, base+path, bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		var v map[string]json.RawMessage
		if err = json.Unmarshal(b, &v); err != nil {
			t.Fatalf("invalid response %s: %v", b, err)
		}
		if string(v["code"]) != "0" {
			t.Fatalf("API failure %s %s: %s", method, path, b)
		}
		return v
	}
	call("POST", "/groups", `{"name":"网站"}`)
	call("POST", "/groups/assign", `{"zone":"public","port":"80","protocol":"tcp","group":"网站"}`)
	call("POST", "/ports/description", `{"zone":"public","port":"80","protocol":"tcp","description":"网站入口"}`)
	call("POST", "/ports", `{"zone":"public","port":"85","protocol":"tcp"}`)
	if reloads != 1 {
		t.Fatalf("expected automatic reload, got %d", reloads)
	}
	call("POST", "/reload", `{}`)
	if reloads != 2 {
		t.Fatalf("expected manual reload, got %d", reloads)
	}
	v := call("GET", "/ports?zone=public", "")
	var result struct {
		Ports []backend.Port `json:"ports"`
	}
	if err := json.Unmarshal(v["data"], &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Ports) != 2 || result.Ports[0].Group != "网站" || result.Ports[0].Description != "网站入口" || result.Ports[1].Port != "85" {
		t.Fatalf("unexpected response: %s", v["data"])
	}
	call("POST", "/ports/delete", `{"zone":"public","port":"85","protocol":"tcp"}`)
	if len(f.runtime) != 1 || len(f.permanent) != 1 {
		t.Fatal("unexpected rule removal")
	}
	call("POST", "/groups/delete", `{"name":"网站"}`)
	if len(f.runtime) != 1 || len(f.permanent) != 1 {
		t.Fatal("group deletion changed firewall")
	}
	call("POST", "/outbound", `{"port":"25","protocol":"tcp"}`)
	if reloads != 3 || len(policy.runtime.Rules) != 1 || len(policy.permanent.Rules) != 1 {
		t.Fatalf("outbound add or reload failed: %#v", policy)
	}
	out := call("GET", "/outbound", "")
	var resultOut struct {
		Ports []backend.OutboundPort `json:"ports"`
	}
	if err := json.Unmarshal(out["data"], &resultOut); err != nil || len(resultOut.Ports) != 1 || !resultOut.Ports[0].Runtime || !resultOut.Ports[0].Permanent {
		t.Fatalf("outbound result: %s %v", out["data"], err)
	}
	call("POST", "/outbound/edit", `{"oldPort":"25","oldProtocol":"tcp","port":"26","protocol":"tcp"}`)
	if reloads != 4 {
		t.Fatal("outbound edit did not reload")
	}
	call("POST", "/outbound/delete", `{"port":"26","protocol":"tcp"}`)
	if len(policy.runtime.Rules) != 0 || len(policy.permanent.Rules) != 0 {
		t.Fatal("outbound rule was not removed")
	}
	call("POST", "/ports", `{"zone":"public","port":"86","protocol":"tcp","action":"reject"}`)
	if reloads != 5 || len(f.runtimeRich["public"]) != 1 || len(f.permanentRich["public"]) != 1 {
		t.Fatal("reject was not added and reloaded")
	}
	call("POST", "/ports/edit", `{"zone":"public","oldPort":"86","oldProtocol":"tcp","oldAction":"reject","port":"87","protocol":"udp","action":"allow"}`)
	if reloads != 6 || len(f.runtimeRich["public"]) != 0 || f.runtime["public/udp/87"].Port != "87" {
		t.Fatal("rule was not edited and reloaded")
	}
	call("POST", "/ports/edit", `{"zone":"public","oldPort":"80","oldProtocol":"tcp","oldAction":"allow","port":"80","protocol":"tcp","action":"reject"}`)
	if reloads != 7 || len(f.runtimeRich["public"]) != 1 || f.runtime["public/tcp/80"].Port != "" {
		t.Fatal("same-port switch to reject failed")
	}
	call("POST", "/ports/edit", `{"zone":"public","oldPort":"80","oldProtocol":"tcp","oldAction":"reject","port":"80","protocol":"tcp","action":"allow"}`)
	if reloads != 8 || len(f.runtimeRich["public"]) != 0 || f.runtime["public/tcp/80"].Port != "80" {
		t.Fatal("same-port switch to allow failed")
	}
}
