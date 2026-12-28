package firewalld

import (
	"context"
	"fmt"
	"time"

	"github.com/godbus/dbus/v5"
)

const service = "org.fedoraproject.FirewallD1"
const rootPath = dbus.ObjectPath("/org/fedoraproject/FirewallD1")
const configPath = dbus.ObjectPath("/org/fedoraproject/FirewallD1/config")

type dbusCall func(context.Context, dbus.ObjectPath, string, ...interface{}) ([]interface{}, error)
type DBus struct{ call dbusCall }

func NewDBus() *DBus { return &DBus{call: systemCall} }
func (d *DBus) Reload(ctx context.Context) error {
	_, err := d.call(ctx, rootPath, service+".reload")
	return err
}
func systemCall(ctx context.Context, path dbus.ObjectPath, method string, args ...interface{}) ([]interface{}, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	c, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil, fmt.Errorf("无法连接宿主机 D-Bus，请检查 socket 挂载及 firewalld: %w", err)
	}
	defer c.Close()
	call := c.Object(service, path).CallWithContext(ctx, method, 0, args...)
	return call.Body, call.Err
}
func (d *DBus) Zones(ctx context.Context) ([]string, string, error) {
	body, e := d.call(ctx, rootPath, service+".zone.getZones")
	if e != nil {
		return nil, "", e
	}
	var zones []string
	if e = dbus.Store(body, &zones); e != nil {
		return nil, "", e
	}
	body, e = d.call(ctx, rootPath, service+".getDefaultZone")
	if e != nil {
		return nil, "", e
	}
	var def string
	if e = dbus.Store(body, &def); e != nil {
		return nil, "", e
	}
	return zones, def, nil
}
func (d *DBus) zonePath(ctx context.Context, zone string) (dbus.ObjectPath, error) {
	body, err := d.call(ctx, configPath, service+".config.getZoneByName", zone)
	if err != nil {
		return "", err
	}
	var path dbus.ObjectPath
	err = dbus.Store(body, &path)
	return path, err
}
func (d *DBus) Ports(ctx context.Context, zone string, permanent bool) ([]Port, error) {
	result := []Port{}
	if permanent {
		path, err := d.zonePath(ctx, zone)
		if err != nil {
			return nil, err
		}
		body, err := d.call(ctx, path, service+".config.zone.getPorts")
		if err != nil {
			return nil, err
		}
		var pairs []struct {
			Port     string
			Protocol string
		}
		if err = dbus.Store(body, &pairs); err != nil {
			return nil, err
		}
		for _, v := range pairs {
			result = append(result, Port{Zone: zone, Port: v.Port, Protocol: v.Protocol})
		}
	} else {
		body, err := d.call(ctx, rootPath, service+".zone.getPorts", zone)
		if err != nil {
			return nil, err
		}
		var pairs [][]string
		if err = dbus.Store(body, &pairs); err != nil {
			return nil, err
		}
		for _, v := range pairs {
			if len(v) != 2 {
				return nil, fmt.Errorf("firewalld 返回无效端口数据")
			}
			result = append(result, Port{Zone: zone, Port: v[0], Protocol: v[1]})
		}
	}
	return result, nil
}
func (d *DBus) Change(ctx context.Context, p Port, permanent, add bool) error {
	method := "removePort"
	if add {
		method = "addPort"
	}
	if permanent {
		path, err := d.zonePath(ctx, p.Zone)
		if err != nil {
			return err
		}
		_, err = d.call(ctx, path, service+".config.zone."+method, p.Port, p.Protocol)
		return err
	}
	if add {
		_, err := d.call(ctx, rootPath, service+".zone."+method, p.Zone, p.Port, p.Protocol, int32(0))
		return err
	}
	_, err := d.call(ctx, rootPath, service+".zone."+method, p.Zone, p.Port, p.Protocol)
	return err
}

func (d *DBus) RichRules(ctx context.Context, zone string, permanent bool) ([]string, error) {
	var body []interface{}
	var err error
	if permanent {
		var path dbus.ObjectPath
		path, err = d.zonePath(ctx, zone)
		if err != nil {
			return nil, err
		}
		body, err = d.call(ctx, path, service+".config.zone.getRichRules")
	} else {
		body, err = d.call(ctx, rootPath, service+".zone.getRichRules", zone)
	}
	if err != nil {
		return nil, err
	}
	var rules []string
	if err = dbus.Store(body, &rules); err != nil {
		return nil, err
	}
	return rules, nil
}
func (d *DBus) ChangeRich(ctx context.Context, zone, rule string, permanent, add bool) error {
	method := "removeRichRule"
	if add {
		method = "addRichRule"
	}
	if permanent {
		path, err := d.zonePath(ctx, zone)
		if err != nil {
			return err
		}
		_, err = d.call(ctx, path, service+".config.zone."+method, rule)
		return err
	}
	if add {
		_, err := d.call(ctx, rootPath, service+".zone."+method, zone, rule, int32(0))
		return err
	}
	_, err := d.call(ctx, rootPath, service+".zone."+method, zone, rule)
	return err
}

func (d *DBus) policyPath(ctx context.Context) (dbus.ObjectPath, error) {
	body, err := d.call(ctx, configPath, service+".config.getPolicyByName", outboundPolicyName)
	if err != nil {
		return "", err
	}
	var path dbus.ObjectPath
	err = dbus.Store(body, &path)
	return path, err
}
func (d *DBus) ReadPolicy(ctx context.Context, permanent bool) (PolicyState, error) {
	state := PolicyState{}
	path, listMethod := rootPath, service+".policy.getPolicies"
	if permanent {
		path, listMethod = configPath, service+".config.getPolicyNames"
	}
	body, err := d.call(ctx, path, listMethod)
	if err != nil {
		return state, err
	}
	var names []string
	if err = dbus.Store(body, &names); err != nil {
		return state, err
	}
	for _, name := range names {
		if name == outboundPolicyName {
			state.Exists = true
			break
		}
	}
	if !state.Exists {
		return state, nil
	}
	var settings map[string]dbus.Variant
	if permanent {
		path, err = d.policyPath(ctx)
		if err != nil {
			return state, err
		}
		body, err = d.call(ctx, path, service+".config.policy.getSettings")
	} else {
		body, err = d.call(ctx, rootPath, service+".policy.getPolicySettings", outboundPolicyName)
	}
	if err != nil {
		return state, err
	}
	if err = dbus.Store(body, &settings); err != nil {
		return state, err
	}
	readStrings := func(name string) ([]string, error) {
		value, ok := settings[name]
		if !ok {
			return nil, nil
		}
		result, ok := value.Value().([]string)
		if !ok {
			return nil, fmt.Errorf("firewalld 策略字段 %s 类型无效", name)
		}
		return result, nil
	}
	if state.Ingress, err = readStrings("ingress_zones"); err != nil {
		return state, err
	}
	if state.Egress, err = readStrings("egress_zones"); err != nil {
		return state, err
	}
	if state.Rules, err = readStrings("rich_rules"); err != nil {
		return state, err
	}
	if value, ok := settings["target"]; ok {
		state.Target, _ = value.Value().(string)
	}
	return state, nil
}
func (d *DBus) CreatePolicy(ctx context.Context, rules []string) error {
	settings := map[string]dbus.Variant{"ingress_zones": dbus.MakeVariant([]string{"HOST"}), "egress_zones": dbus.MakeVariant([]string{"ANY"}), "target": dbus.MakeVariant("CONTINUE"), "priority": dbus.MakeVariant(int32(-1)), "rich_rules": dbus.MakeVariant(rules)}
	_, err := d.call(ctx, configPath, service+".config.addPolicy", outboundPolicyName, settings)
	return err
}
func (d *DBus) WritePolicyRules(ctx context.Context, permanent bool, rules []string) error {
	settings := map[string]dbus.Variant{"rich_rules": dbus.MakeVariant(rules)}
	if permanent {
		path, err := d.policyPath(ctx)
		if err != nil {
			return err
		}
		_, err = d.call(ctx, path, service+".config.policy.update", settings)
		return err
	}
	_, err := d.call(ctx, rootPath, service+".policy.setPolicySettings", outboundPolicyName, settings)
	return err
}
