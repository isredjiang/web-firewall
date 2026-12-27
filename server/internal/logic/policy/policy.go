package policy

import (
	"context"
	"errors"
	"server/internal/service"
)

type sPolicy struct{}

func init() {
	service.RegisterPolicy(New())
}

func New() service.IPolicy {
	return &sPolicy{}
}

func (s *sPolicy) Flush(ctx context.Context) error {
	return errors.New("旧防火墙策略已禁用；请使用 firewalld 管理")
}
