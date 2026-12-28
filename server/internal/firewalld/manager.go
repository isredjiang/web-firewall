// Package firewalld manages only explicit zone ports through the host daemon.
package firewalld

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Port identifies a firewalld zone port (not a service, rich rule or Docker rule).
type Port struct {
	Zone        string `json:"zone"`
	Port        string `json:"port"`
	Protocol    string `json:"protocol"`
	Runtime     bool   `json:"runtime"`
	Permanent   bool   `json:"permanent"`
	Group       string `json:"group"`
	Description string `json:"description"`
}

type Backend interface {
	Zones(context.Context) ([]string, string, error)
	Ports(context.Context, string, bool) ([]Port, error)
	Change(context.Context, Port, bool, bool) error
}

type Manager struct {
	backend Backend
	groups  *Groups
	mu      sync.Mutex
}

func NewManager(backend Backend, groups *Groups) *Manager {
	return &Manager{backend: backend, groups: groups}
}

func (m *Manager) Zones(ctx context.Context) ([]string, string, error) { return m.backend.Zones(ctx) }

func validPort(p Port) error {
	if !regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`).MatchString(p.Zone) {
		return fmt.Errorf("无效区域")
	}
	if p.Protocol != "tcp" && p.Protocol != "udp" {
		return fmt.Errorf("协议必须为 tcp 或 udp")
	}
	parts := strings.Split(p.Port, "-")
	if len(parts) > 2 {
		return fmt.Errorf("无效端口")
	}
	for _, part := range parts {
		if !regexp.MustCompile(`^[0-9]{1,5}$`).MatchString(part) {
			return fmt.Errorf("无效端口")
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 1 || n > 65535 {
			return fmt.Errorf("端口必须在 1 到 65535 之间")
		}
	}
	if len(parts) == 2 {
		a, _ := strconv.Atoi(parts[0])
		b, _ := strconv.Atoi(parts[1])
		if a >= b {
			return fmt.Errorf("端口范围起点必须小于终点")
		}
	}
	return nil
}

func key(p Port) string { return p.Zone + "/" + p.Protocol + "/" + p.Port }

func (m *Manager) List(ctx context.Context, zone string) ([]Port, error) {
	if err := validPort(Port{Zone: zone, Port: "1", Protocol: "tcp"}); err != nil {
		return nil, err
	}
	runtime, err := m.backend.Ports(ctx, zone, false)
	if err != nil {
		return nil, fmt.Errorf("读取运行配置: %w", err)
	}
	permanent, err := m.backend.Ports(ctx, zone, true)
	if err != nil {
		return nil, fmt.Errorf("读取永久配置: %w", err)
	}
	all := make(map[string]Port)
	for _, p := range runtime {
		p.Zone = zone
		p.Runtime = true
		all[key(p)] = p
	}
	for _, p := range permanent {
		p.Zone = zone
		k := key(p)
		existing := all[k]
		if existing.Zone == "" {
			existing = p
		}
		existing.Permanent = true
		all[k] = existing
	}
	assignments, err := m.groups.Assignments()
	if err != nil {
		return nil, err
	}
	descriptions, err := m.groups.Descriptions()
	if err != nil {
		return nil, err
	}
	list := make([]Port, 0, len(all))
	for k, p := range all {
		p.Group = assignments[k]
		p.Description = descriptions[k]
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool {
		a, _ := strconv.Atoi(strings.SplitN(list[i].Port, "-", 2)[0])
		b, _ := strconv.Atoi(strings.SplitN(list[j].Port, "-", 2)[0])
		if a != b {
			return a < b
		}
		if list[i].Port != list[j].Port {
			return list[i].Port < list[j].Port
		}
		return list[i].Protocol < list[j].Protocol
	})
	return list, nil
}

// Set updates only the specified port, compensating the first change if the
// second fails. No reload is used: unrelated runtime-only rules are preserved.
func (m *Manager) Set(ctx context.Context, p Port, add bool) error {
	if err := validPort(p); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	list, err := m.List(ctx, p.Zone)
	if err != nil {
		return err
	}
	var current Port
	for _, v := range list {
		if key(v) == key(p) {
			current = v
			break
		}
	}
	needRuntime := current.Runtime != add
	needPermanent := current.Permanent != add
	if !needRuntime && !needPermanent {
		return fmt.Errorf("端口已处于目标状态")
	}
	// Persistent first avoids changing the live firewall when persistence fails.
	if needPermanent {
		if err = m.backend.Change(ctx, p, true, add); err != nil {
			return fmt.Errorf("修改永久配置失败: %w", err)
		}
	}
	if needRuntime {
		if err = m.backend.Change(ctx, p, false, add); err != nil {
			if needPermanent {
				if rollback := m.backend.Change(ctx, p, true, !add); rollback != nil {
					return fmt.Errorf("修改运行配置失败: %v；永久配置回滚失败: %v，请手动检查", err, rollback)
				}
			}
			return fmt.Errorf("修改运行配置失败，永久配置已回滚: %w", err)
		}
	}
	return nil
}

func (m *Manager) Groups() *Groups { return m.groups }

func (m *Manager) Assign(ctx context.Context, p Port, group string) error {
	if err := validPort(p); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	ports, err := m.List(ctx, p.Zone)
	if err != nil {
		return err
	}
	for _, v := range ports {
		if key(v) == key(p) {
			return m.groups.Assign(key(p), group)
		}
	}
	return fmt.Errorf("该区域中不存在此端口")
}

func (m *Manager) Describe(ctx context.Context, p Port, description string) error {
	if err := validPort(p); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	ports, err := m.List(ctx, p.Zone)
	if err != nil {
		return err
	}
	for _, v := range ports {
		if key(v) == key(p) {
			return m.groups.Describe(key(p), description)
		}
	}
	return fmt.Errorf("该区域中不存在此端口")
}
