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
