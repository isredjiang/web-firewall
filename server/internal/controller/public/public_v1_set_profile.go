package public

import (
	"context"
	"server/internal/account"
	"server/internal/dao"
	"server/internal/service"

	"server/api/public/v1"
)

func (c *ControllerV1) SetProfile(ctx context.Context, req *v1.SetProfileReq) (res *v1.SetProfileRes, err error) {

	// 调用用户自己的属性去更新密码
	userID := service.BizCtx().Get(ctx).User.ID
	err = account.SaveProfile(ctx, dao.Users.DB(), userID, account.Profile{Loginname: req.Loginname, Username: req.Username, Email: req.Email, Phone: req.Phone, Bind: req.Bind, AuthenticateID: req.AuthenticateId})

	if err != nil {
		return nil, err
	}
	return &v1.SetProfileRes{}, nil
}
