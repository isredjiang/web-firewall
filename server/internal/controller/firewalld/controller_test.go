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

type fakeFirewall struct{ runtime, permanent map[string]backend.Port }

func (f *fakeFirewall) Zones(context.Context) ([]string, string, error) {
	return []string{"public"}, "public", nil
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
	f := &fakeFirewall{runtime: map[string]backend.Port{"public/tcp/80": p}, permanent: map[string]backend.Port{"public/tcp/80": p}}
	c := &Controller{manager: backend.NewManager(f, backend.NewGroups(filepath.Join(t.TempDir(), "groups.json")))}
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
	call("POST", "/ports", `{"zone":"public","port":"85","protocol":"tcp"}`)
	v := call("GET", "/ports?zone=public", "")
	var result struct {
		Ports []backend.Port `json:"ports"`
	}
	if err := json.Unmarshal(v["data"], &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Ports) != 2 || result.Ports[0].Group != "网站" || result.Ports[1].Port != "85" {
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
}
