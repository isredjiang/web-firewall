package firewalld

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

type fakeBackend struct {
	runtime, permanent         map[string]Port
	runtimeRich, permanentRich map[string]map[string]bool
	calls                      []string
	fail                       string
	failPort                   string
}

func newFake() *fakeBackend {
	return &fakeBackend{runtime: map[string]Port{}, permanent: map[string]Port{}, runtimeRich: map[string]map[string]bool{}, permanentRich: map[string]map[string]bool{}}
}
func (f *fakeBackend) RichRules(_ context.Context, zone string, permanent bool) ([]string, error) {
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
func (f *fakeBackend) ChangeRich(_ context.Context, zone, rule string, permanent, add bool) error {
	data := f.runtimeRich
	side := "runtime"
	if permanent {
		data = f.permanentRich
		side = "permanent"
	}
	action := "remove"
	if add {
		action = "add"
	}
	f.calls = append(f.calls, side+":"+action)
	if f.fail == side+":"+action {
		return errors.New("simulated failure")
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
	if f.fail == call && (f.failPort == "" || f.failPort == p.Port) {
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

func TestRejectAndEditPreservesMetadata(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	g := NewGroups(filepath.Join(t.TempDir(), "groups.json"))
	m := NewManager(f, g)
	old := Port{Zone: "public", Port: "80", Protocol: "tcp", Action: "allow"}
	if err := m.Set(ctx, old, true); err != nil {
		t.Fatal(err)
	}
	if err := g.Add("网站"); err != nil {
		t.Fatal(err)
	}
	if err := m.Assign(ctx, old, "网站"); err != nil {
		t.Fatal(err)
	}
	if err := m.Describe(ctx, old, "旧备注"); err != nil {
		t.Fatal(err)
	}
	other := `rule family="ipv4" source address="192.0.2.1" reject`
	f.runtimeRich["public"] = map[string]bool{other: true}
	f.permanentRich["public"] = map[string]bool{other: true}
	next := Port{Zone: "public", Port: "85", Protocol: "udp", Action: "reject"}
	if err := m.Edit(ctx, old, next); err != nil {
		t.Fatal(err)
	}
	list, err := m.List(ctx, "public")
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v %v", list, err)
	}
	if list[0].Port != "85" || list[0].Action != "reject" || list[0].Group != "网站" || list[0].Description != "旧备注" || !list[0].Runtime || !list[0].Permanent {
		t.Fatalf("edited: %+v", list[0])
	}
	if !f.runtimeRich["public"][other] || !f.permanentRich["public"][other] {
		t.Fatal("unrelated rich rule removed")
	}
	if err := m.Set(ctx, next, false); err != nil {
		t.Fatal(err)
	}
	if !f.runtimeRich["public"][other] {
		t.Fatal("unrelated rule removed")
	}
}
func TestEditRejectsConflicts(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	m := NewManager(f, NewGroups(filepath.Join(t.TempDir(), "groups.json")))
	a := Port{Zone: "public", Port: "80", Protocol: "tcp"}
	b := Port{Zone: "public", Port: "81", Protocol: "tcp"}
	if err := m.Set(ctx, a, true); err != nil {
		t.Fatal(err)
	}
	if err := m.Set(ctx, b, true); err != nil {
		t.Fatal(err)
	}
	if err := m.Edit(ctx, a, b); err == nil {
		t.Fatal("allowed overwrite")
	}
	if len(f.runtime) != 2 || len(f.permanent) != 2 {
		t.Fatal("existing rules changed")
	}
}

func TestEditRollsBackNewRuleWhenOldRemovalFails(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	m := NewManager(f, NewGroups(filepath.Join(t.TempDir(), "groups.json")))
	old := Port{Zone: "public", Port: "80", Protocol: "tcp"}
	next := Port{Zone: "public", Port: "81", Protocol: "tcp"}
	if err := m.Set(ctx, old, true); err != nil {
		t.Fatal(err)
	}
	f.fail = "permanent:remove"
	f.failPort = "80"
	if err := m.Edit(ctx, old, next); err == nil {
		t.Fatal("expected edit failure")
	}
	if len(f.runtime) != 1 || len(f.permanent) != 1 || f.runtime[key(old)].Port != "80" || f.permanent[key(old)].Port != "80" {
		t.Fatalf("original not preserved: %#v %#v", f.runtime, f.permanent)
	}
}

func TestToggleAllowRejectOnSamePortPreservesMetadata(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	g := NewGroups(filepath.Join(t.TempDir(), "groups.json"))
	m := NewManager(f, g)
	allowed := Port{Zone: "public", Port: "8080", Protocol: "tcp", Action: "allow"}
	rejected := Port{Zone: "public", Port: "8080", Protocol: "tcp", Action: "reject"}
	if err := m.Set(ctx, allowed, true); err != nil {
		t.Fatal(err)
	}
	if err := g.Add("应用"); err != nil {
		t.Fatal(err)
	}
	if err := m.Assign(ctx, allowed, "应用"); err != nil {
		t.Fatal(err)
	}
	if err := m.Describe(ctx, allowed, "管理页面"); err != nil {
		t.Fatal(err)
	}
	if err := m.Edit(ctx, allowed, rejected); err != nil {
		t.Fatal(err)
	}
	list, err := m.List(ctx, "public")
	if err != nil || len(list) != 1 || list[0].Action != "reject" || list[0].Group != "应用" || list[0].Description != "管理页面" || !list[0].Runtime || !list[0].Permanent {
		t.Fatalf("reject toggle failed: %+v %v", list, err)
	}
	if err := m.Edit(ctx, rejected, allowed); err != nil {
		t.Fatal(err)
	}
	list, err = m.List(ctx, "public")
	if err != nil || len(list) != 1 || list[0].Action != "allow" || list[0].Group != "应用" || list[0].Description != "管理页面" || !list[0].Runtime || !list[0].Permanent {
		t.Fatalf("allow toggle failed: %+v %v", list, err)
	}
	if err := m.Set(ctx, rejected, true); err != nil {
		t.Fatal(err)
	}
	if err := m.Edit(ctx, allowed, rejected); err == nil {
		t.Fatal("must not overwrite existing reject rule")
	}
	list, err = m.List(ctx, "public")
	if err != nil || len(list) != 2 {
		t.Fatalf("conflicting rules changed: %+v %v", list, err)
	}
}
