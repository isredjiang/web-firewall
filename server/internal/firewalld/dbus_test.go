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
	}
	if len(calls) != 11 {
		t.Fatalf("unexpected call count %d: %v", len(calls), calls)
	}
}
