package account

import (
	"context"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
)

type Profile struct {
	Loginname              *string
	Username, Email, Phone string
	Bind                   bool
	AuthenticateID         int
}

func SaveProfile(ctx context.Context, db gdb.DB, userID int64, profile Profile) error {
	data := map[string]interface{}{"username": profile.Username, "email": profile.Email, "mobile": profile.Phone, "totp_state": profile.Bind, "authenticate_id": profile.AuthenticateID}
	if profile.Loginname != nil {
		if err := ValidateLoginName(ctx, db, userID, *profile.Loginname); err != nil {
			return err
		}
		data["loginname"] = *profile.Loginname
	}
	_, err := db.Model("users").Ctx(ctx).Where("id", userID).Data(data).Update()
	return err
}

// ValidateLoginName accepts email-shaped login names without forcing email syntax.
func ValidateLoginName(ctx context.Context, db gdb.DB, userID int64, name string) error {
	if name == "" || name != strings.TrimSpace(name) || utf8.RuneCountInString(name) > 128 || strings.IndexFunc(name, unicode.IsSpace) >= 0 {
		return fmt.Errorf("登录账号不能为空、包含空格或超过128字")
	}
	count, err := db.Model("users").Ctx(ctx).Where("loginname", name).WhereNot("id", userID).Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("登录账号已被使用")
	}
	return nil
}
