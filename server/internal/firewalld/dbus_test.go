package firewalld

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestDBusProtocol(t *testing.T) {
	ctx := context.Background()
	var calls []string
	zonePath := dbus.ObjectPath("/org/fedoraproject/FirewallD1/config/zone/1")
	d := &DBus{call: func(_ context.Context, path dbus.ObjectPath, method string, args ...interface{}) ([]interface{}, error) {
		calls = append(calls, method)
		switch method {
		case service + ".zone.getZones":
			return []interface{}{[]string{"public", "home"}}, nil
		case service + ".getDefaultZone":
			return []interface{}{"public"}, nil
		case service + ".config.getZoneByName":
			if path != configPath || !reflect.DeepEqual(args, []interface{}{"public"}) {
				t.Fatal(path, args)
			}
			return []interface{}{zonePath}, nil
		case service + ".zone.getPorts":
			return []interface{}{[][]string{{"80", "tcp"}}}, nil
		case service + ".config.zone.getPorts":
			if path != zonePath {
				t.Fatal(path)
			}
			return []interface{}{[]struct {
				Port     string
				Protocol string
			}{{"80", "tcp"}}}, nil
		case service + ".zone.addPort":
			if !reflect.DeepEqual(args, []interface{}{"public", "80", "tcp", int32(0)}) {
				t.Fatal(args)
			}
			return []interface{}{"public"}, nil
		case service + ".zone.removePort":
			if !reflect.DeepEqual(args, []interface{}{"public", "80", "tcp"}) {
				t.Fatal(args)
			}
			return []interface{}{"public"}, nil
		case service + ".config.zone.addPort", service + ".config.zone.removePort":
			if path != zonePath || !reflect.DeepEqual(args, []interface{}{"80", "tcp"}) {
				t.Fatal(path, args)
			}
			return nil, nil
		case service + ".zone.getRichRules":
			if !reflect.DeepEqual(args, []interface{}{"public"}) {
				t.Fatal(args)
			}
			return []interface{}{[]string{`rule port port="85" protocol="tcp" reject`}}, nil
		case service + ".config.zone.getRichRules":
			if path != zonePath {
				t.Fatal(path)
			}
			return []interface{}{[]string{`rule port port="85" protocol="tcp" reject`}}, nil
		case service + ".zone.addRichRule":
			if !reflect.DeepEqual(args, []interface{}{"public", `rule port port="85" protocol="tcp" reject`, int32(0)}) {
				t.Fatal(args)
			}
			return []interface{}{"public"}, nil
		case service + ".zone.removeRichRule":
			if !reflect.DeepEqual(args, []interface{}{"public", `rule port port="85" protocol="tcp" reject`}) {
				t.Fatal(args)
			}
			return []interface{}{"public"}, nil
		case service + ".config.zone.addRichRule", service + ".config.zone.removeRichRule":
			if path != zonePath || !reflect.DeepEqual(args, []interface{}{`rule port port="85" protocol="tcp" reject`}) {
				t.Fatal(path, args)
			}
			return nil, nil
		}
		return nil, fmt.Errorf("unexpected method %s", method)
	}}
	zones, def, err := d.Zones(ctx)
	if err != nil || def != "public" || len(zones) != 2 {
		t.Fatal(zones, def, err)
	}
	for _, permanent := range []bool{false, true} {
		ports, err := d.Ports(ctx, "public", permanent)
		if err != nil || len(ports) != 1 || ports[0].Port != "80" {
			t.Fatal(ports, err)
		}
		for _, add := range []bool{true, false} {
			if err = d.Change(ctx, Port{Zone: "public", Port: "80", Protocol: "tcp"}, permanent, add); err != nil {
				t.Fatal(err)
			}
		}
		rules, err := d.RichRules(ctx, "public", permanent)
		if err != nil || len(rules) != 1 {
			t.Fatal(rules, err)
		}
		for _, add := range []bool{true, false} {
			if err = d.ChangeRich(ctx, "public", rules[0], permanent, add); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(calls) != 20 {
		t.Fatalf("unexpected call count %d: %v", len(calls), calls)
	}
}

func TestOutboundDBusProtocol(t *testing.T) {
	ctx := context.Background()
	policyPath := dbus.ObjectPath("/org/fedoraproject/FirewallD1/config/policy/1")
	settings := map[string]dbus.Variant{"ingress_zones": dbus.MakeVariant([]string{"HOST"}), "egress_zones": dbus.MakeVariant([]string{"ANY"}), "target": dbus.MakeVariant("CONTINUE"), "rich_rules": dbus.MakeVariant([]string{`rule port port="25" protocol="tcp" reject`})}
	var calls []string
	d := &DBus{call: func(_ context.Context, path dbus.ObjectPath, method string, args ...interface{}) ([]interface{}, error) {
		calls = append(calls, method)
		switch method {
		case service + ".policy.getPolicies", service + ".config.getPolicyNames":
			return []interface{}{[]string{outboundPolicyName}}, nil
		case service + ".config.getPolicyByName":
			if path != configPath || !reflect.DeepEqual(args, []interface{}{outboundPolicyName}) {
				t.Fatal(path, args)
			}
			return []interface{}{policyPath}, nil
		case service + ".config.policy.getSettings":
			if path != policyPath {
				t.Fatal(path)
			}
			return []interface{}{settings}, nil
		case service + ".policy.getPolicySettings":
			if !reflect.DeepEqual(args, []interface{}{outboundPolicyName}) {
				t.Fatal(args)
			}
			return []interface{}{settings}, nil
		case service + ".config.addPolicy":
			if path != configPath || len(args) != 2 || args[0] != outboundPolicyName {
				t.Fatal(path, args)
			}
			return []interface{}{policyPath}, nil
		case service + ".config.policy.update":
			if path != policyPath || len(args) != 1 {
				t.Fatal(path, args)
			}
			return nil, nil
		case service + ".policy.setPolicySettings":
			if path != rootPath || len(args) != 2 || args[0] != outboundPolicyName {
				t.Fatal(path, args)
			}
			return nil, nil
		case service + ".reload":
			if path != rootPath || len(args) != 0 {
				t.Fatal(path, args)
			}
			return nil, nil
		}
		return nil, fmt.Errorf("unexpected method %s", method)
	}}
	for _, permanent := range []bool{false, true} {
		state, err := d.ReadPolicy(ctx, permanent)
		if err != nil || !state.Exists || state.Target != "CONTINUE" || len(state.Rules) != 1 {
			t.Fatal(state, err)
		}
		if err = d.WritePolicyRules(ctx, permanent, []string{}); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.CreatePolicy(ctx, []string{}); err != nil {
		t.Fatal(err)
	}
	if err := d.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 10 {
		t.Fatalf("unexpected calls: %v", calls)
	}
}
