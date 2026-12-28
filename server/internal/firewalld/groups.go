package firewalld

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

// Groups is panel-only metadata. It never modifies firewalld configuration.
type Groups struct {
	path string
	mu   sync.Mutex
}
type groupData struct {
	Groups       []string          `json:"groups"`
	Assignments  map[string]string `json:"assignments"`
	Descriptions map[string]string `json:"descriptions,omitempty"`
}

func NewGroups(path string) *Groups { return &Groups{path: path} }
func (g *Groups) load() (groupData, error) {
	d := groupData{Groups: []string{}, Assignments: map[string]string{}, Descriptions: map[string]string{}}
	b, err := os.ReadFile(g.path)
	if os.IsNotExist(err) {
		return d, nil
	}
	if err != nil {
		return d, err
	}
	if err = json.Unmarshal(b, &d); err != nil {
		return d, fmt.Errorf("读取分组数据失败: %w", err)
	}
	if d.Assignments == nil {
		d.Assignments = map[string]string{}
	}
	if d.Descriptions == nil {
		d.Descriptions = map[string]string{}
	}
	return d, nil
}
func (g *Groups) save(d groupData) error {
	if err := os.MkdirAll(filepath.Dir(g.path), 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(g.path), ".groups-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	if _, err = f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(name, g.path)
}
func validGroup(name string) bool {
	return name == strings.TrimSpace(name) && name != "" && utf8.RuneCountInString(name) <= 50
}
func (g *Groups) List() ([]string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	d, e := g.load()
	sort.Strings(d.Groups)
	return d.Groups, e
}
func (g *Groups) Assignments() (map[string]string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	d, e := g.load()
	return d.Assignments, e
}
func (g *Groups) Descriptions() (map[string]string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	d, e := g.load()
	return d.Descriptions, e
}
func (g *Groups) Describe(key, description string) error {
	if utf8.RuneCountInString(description) > 500 {
		return fmt.Errorf("描述不能超过500字")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	d, err := g.load()
	if err != nil {
		return err
	}
	if description == "" {
		delete(d.Descriptions, key)
	} else {
		d.Descriptions[key] = description
	}
	return g.save(d)
}
func (g *Groups) Add(name string) error {
	if !validGroup(name) {
		return fmt.Errorf("分组名称不能为空或超过50字")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	d, e := g.load()
	if e != nil {
		return e
	}
	for _, v := range d.Groups {
		if v == name {
			return fmt.Errorf("分组已存在")
		}
	}
	d.Groups = append(d.Groups, name)
	return g.save(d)
}
func (g *Groups) Delete(name string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	d, e := g.load()
	if e != nil {
		return e
	}
	found := false
	groups := make([]string, 0, len(d.Groups))
	for _, v := range d.Groups {
		if v == name {
			found = true
		} else {
			groups = append(groups, v)
		}
	}
	if !found {
		return fmt.Errorf("分组不存在")
	}
	d.Groups = groups
	for k, v := range d.Assignments {
		if v == name {
			delete(d.Assignments, k)
		}
	}
	return g.save(d)
}
func (g *Groups) Assign(key, group string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	d, e := g.load()
	if e != nil {
		return e
	}
	if group == "" {
		delete(d.Assignments, key)
		return g.save(d)
	}
	for _, v := range d.Groups {
		if v == group {
			d.Assignments[key] = group
			return g.save(d)
		}
	}
	return fmt.Errorf("分组不存在")
}

// Move transfers panel metadata without changing the firewall itself.
func (g *Groups) Move(oldKey, newKey string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	d, err := g.load()
	if err != nil {
		return err
	}
	if value, ok := d.Assignments[oldKey]; ok {
		d.Assignments[newKey] = value
	} else {
		delete(d.Assignments, newKey)
	}
	if value, ok := d.Descriptions[oldKey]; ok {
		d.Descriptions[newKey] = value
	} else {
		delete(d.Descriptions, newKey)
	}
	delete(d.Assignments, oldKey)
	delete(d.Descriptions, oldKey)
	return g.save(d)
}
