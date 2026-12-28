package firewalld

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

type fakeBackend struct {
	runtime, permanent map[string]Port
	calls              []string
	fail               string
}

func newFake() *fakeBackend {
	return &fakeBackend{runtime: map[string]Port{}, permanent: map[string]Port{}}
}
func (f *fakeBackend) Zones(context.Context) ([]string, string, error) {
	return []string{"public", "home"}, "public", nil
}
func (f *fakeBackend) Ports(_ context.Context, zone string, permanent bool) ([]Port, error) {
	data := f.runtime
	if permanent {
		data = f.permanent
	}
	out := []Port{}
	for _, p := range data {
		if p.Zone == zone {
			out = append(out, p)
		}
	}
	return out, nil
}
func (f *fakeBackend) Change(_ context.Context, p Port, permanent, add bool) error {
	side := "runtime"
	data := f.runtime
	if permanent {
		side = "permanent"
		data = f.permanent
	}
	action := "remove"
	if add {
		action = "add"
	}
	call := side + ":" + action
	f.calls = append(f.calls, call)
	if f.fail == call {
		return errors.New("simulated failure")
	}
	if add {
		data[key(p)] = p
	} else {
		delete(data, key(p))
	}
	return nil
}

func TestExistingPortsAndGroups(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	p := Port{Zone: "public", Port: "80", Protocol: "tcp"}
	q := Port{Zone: "public", Port: "81", Protocol: "tcp"}
	f.runtime[key(p)] = p
	f.permanent[key(p)] = p
	f.permanent[key(q)] = q
	path := filepath.Join(t.TempDir(), "groups.json")
	g := NewGroups(path)
	m := NewManager(f, g)
	if err := g.Add("网站"); err != nil {
		t.Fatal(err)
	}
	if err := m.Assign(ctx, p, "网站"); err != nil {
		t.Fatal(err)
	}
	list, err := m.List(ctx, "public")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Group != "网站" || !list[0].Runtime || !list[0].Permanent || list[1].Runtime || !list[1].Permanent {
		t.Fatalf("unexpected list: %#v", list)
	}
	groups, err := NewGroups(path).List()
	if err != nil || !reflect.DeepEqual(groups, []string{"网站"}) {
		t.Fatalf("not persisted: %v %v", groups, err)
	}
	if err := g.Delete("网站"); err != nil {
		t.Fatal(err)
	}
	list, err = m.List(ctx, "public")
	if err != nil || list[0].Group != "" || len(f.permanent) != 2 || len(f.runtime) != 1 {
		t.Fatalf("deleting group changed ports: %#v %v", list, err)
	}
}

func TestAddRemoveAndRollback(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	m := NewManager(f, NewGroups(filepath.Join(t.TempDir(), "groups.json")))
	p := Port{Zone: "public", Port: "8080-8200", Protocol: "tcp"}
	f.fail = "runtime:add"
	if err := m.Set(ctx, p, true); err == nil {
		t.Fatal("expected failure")
	}
	if len(f.permanent) != 0 || len(f.runtime) != 0 {
		t.Fatal("rollback did not restore state")
	}
	if !reflect.DeepEqual(f.calls, []string{"permanent:add", "runtime:add", "permanent:remove"}) {
		t.Fatal(f.calls)
	}
	f.fail = ""
	f.calls = nil
	if err := m.Set(ctx, p, true); err != nil {
		t.Fatal(err)
	}
	if len(f.permanent) != 1 || len(f.runtime) != 1 {
		t.Fatal("missing port")
	}
	other := Port{Zone: "public", Port: "22", Protocol: "tcp"}
	f.runtime[key(other)] = other
	f.permanent[key(other)] = other
	if err := m.Set(ctx, p, false); err != nil {
		t.Fatal(err)
	}
	if len(f.permanent) != 1 || len(f.runtime) != 1 || f.runtime[key(other)].Port != "22" {
		t.Fatal("unrelated rule changed")
	}
}
func TestValidationAndPartialState(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	m := NewManager(f, NewGroups(filepath.Join(t.TempDir(), "groups.json")))
	for _, p := range []Port{{Zone: "public", Port: "0", Protocol: "tcp"}, {Zone: "public", Port: "22;rm", Protocol: "tcp"}, {Zone: "public", Port: "90-80", Protocol: "tcp"}, {Zone: "public", Port: "70000", Protocol: "udp"}, {Zone: "../bad", Port: "22", Protocol: "tcp"}, {Zone: "public", Port: "22", Protocol: "icmp"}} {
		if err := m.Set(ctx, p, true); err == nil {
			t.Fatalf("accepted invalid port: %#v", p)
		}
	}
	p := Port{Zone: "home", Port: "53", Protocol: "udp"}
	f.runtime[key(p)] = p
	if err := m.Set(ctx, p, true); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.calls, []string{"permanent:add"}) {
		t.Fatal(f.calls)
	}
	if err := m.Assign(ctx, p, "unknown"); err == nil {
		t.Fatal("accepted unknown group")
	}
	if err := m.Assign(ctx, Port{Zone: "home", Port: "54", Protocol: "udp"}, ""); err == nil {
		t.Fatal("assigned nonexisting port")
	}
}

func TestDescriptionsAndNumericOrder(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	for _, number := range []string{"10011", "81", "8080-8200", "443", "80"} {
		p := Port{Zone: "public", Port: number, Protocol: "tcp"}
		f.runtime[key(p)] = p
		f.permanent[key(p)] = p
	}
	path := filepath.Join(t.TempDir(), "groups.json")
	m := NewManager(f, NewGroups(path))
	p := Port{Zone: "public", Port: "443", Protocol: "tcp"}
	if err := m.Describe(ctx, p, "网站"); err != nil {
		t.Fatal(err)
	}
	list, err := NewManager(f, NewGroups(path)).List(ctx, "public")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"80", "81", "443", "8080-8200", "10011"}
	for i, value := range want {
		if list[i].Port != value {
			t.Fatalf("wrong order: %#v", list)
		}
	}
	if list[2].Description != "网站" {
		t.Fatalf("description not persisted: %#v", list[2])
	}
	if err := m.Describe(ctx, Port{Zone: "public", Port: "44", Protocol: "tcp"}, "bad"); err == nil {
		t.Fatal("description saved for absent port")
	}
}
