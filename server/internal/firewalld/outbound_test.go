package firewalld

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type fakePolicy struct {
	runtime, permanent PolicyState
	failRuntime        bool
}

func (f *fakePolicy) ReadPolicy(_ context.Context, permanent bool) (PolicyState, error) {
	if permanent {
		return f.permanent, nil
	}
	return f.runtime, nil
}
func (f *fakePolicy) CreatePolicy(_ context.Context, rules []string) error {
	f.permanent = PolicyState{Exists: true, Ingress: []string{"HOST"}, Egress: []string{"ANY"}, Target: "CONTINUE", Rules: append([]string{}, rules...)}
	return nil
}
func (f *fakePolicy) WritePolicyRules(_ context.Context, permanent bool, rules []string) error {
	if !permanent && f.failRuntime {
		return errors.New("runtime failed")
	}
	if permanent {
		f.permanent.Rules = append([]string{}, rules...)
	} else {
		f.runtime.Rules = append([]string{}, rules...)
	}
	return nil
}
func TestOutboundCreateThenRuntimeAndRollback(t *testing.T) {
	ctx := context.Background()
	f := &fakePolicy{}
	m := NewOutboundManager(f)
	pending, err := m.Set(ctx, "25", "tcp", true)
	if err != nil || !pending {
		t.Fatalf("create: %v %v", pending, err)
	}
	if f.permanent.Target != "CONTINUE" || !reflect.DeepEqual(f.permanent.Ingress, []string{"HOST"}) || !reflect.DeepEqual(f.permanent.Egress, []string{"ANY"}) {
		t.Fatal(f.permanent)
	}
	list, pending, err := m.List(ctx)
	if err != nil || !pending || len(list) != 1 || list[0].Runtime || !list[0].Permanent {
		t.Fatalf("list: %#v %v %v", list, pending, err)
	}
	f.runtime = f.permanent
	f.runtime.Rules = append([]string{}, f.permanent.Rules...)
	f.permanent.Rules = append(f.permanent.Rules, `rule source address="192.0.2.0/24" reject`)
	f.failRuntime = true
	before := append([]string{}, f.permanent.Rules...)
	if _, err = m.Set(ctx, "443", "tcp", true); err == nil {
		t.Fatal("expected runtime failure")
	}
	if !reflect.DeepEqual(before, f.permanent.Rules) {
		t.Fatal("permanent rules were not restored")
	}
	f.failRuntime = false
	if _, err = m.Set(ctx, "443", "tcp", true); err != nil {
		t.Fatal(err)
	}
	if err = m.Edit(ctx, "443", "tcp", "465", "udp"); err != nil {
		t.Fatal(err)
	}
	if err = m.Edit(ctx, "465", "udp", "25", "tcp"); err == nil {
		t.Fatal("allowed overwriting existing rule")
	}
	if _, err = m.Set(ctx, "25", "tcp", false); err != nil {
		t.Fatal(err)
	}
	if len(f.runtime.Rules) != 1 || len(f.permanent.Rules) != 2 || f.permanent.Rules[0] != `rule source address="192.0.2.0/24" reject` {
		t.Fatalf("unrelated rule changed: %+v %+v", f.runtime, f.permanent)
	}
	if f.runtime.Rules[0] != `rule port port="465" protocol="udp" reject` {
		t.Fatalf("outbound edit missing: %v", f.runtime.Rules)
	}
}
func TestOutboundRefusesForeignPolicyAndBadPort(t *testing.T) {
	ctx := context.Background()
	f := &fakePolicy{permanent: PolicyState{Exists: true, Ingress: []string{"HOST"}, Egress: []string{"ANY"}, Target: "DROP"}}
	m := NewOutboundManager(f)
	if _, err := m.Set(ctx, "25", "tcp", true); err == nil {
		t.Fatal("accepted incompatible policy")
	}
	if _, err := m.Set(ctx, "25;evil", "tcp", true); err == nil {
		t.Fatal("accepted invalid port")
	}
}
