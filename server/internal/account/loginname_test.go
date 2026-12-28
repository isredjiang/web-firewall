package account

import (
	"context"
	"path/filepath"
	"testing"

	_ "github.com/gogf/gf/contrib/drivers/sqlite/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

func TestLoginNameValidation(t *testing.T) {
	path := filepath.ToSlash(filepath.Join(t.TempDir(), "users.db"))
	gdb.SetConfig(gdb.Config{"default": gdb.ConfigGroup{{Link: "sqlite::@file(" + path + ")"}}})
	ctx := context.Background()
	db := g.DB()
	defer db.Close(ctx)
	if _, err := db.Exec(ctx, `CREATE TABLE users (id INTEGER PRIMARY KEY, loginname TEXT UNIQUE, username TEXT, email TEXT, mobile TEXT, totp_state INTEGER, authenticate_id INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO users (id,loginname) VALUES (1,'admin'),(2,'other')`); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"admin", "isredjiang@outlook.com"} {
		if err := ValidateLoginName(ctx, db, 1, name); err != nil {
			t.Fatalf("valid account %q: %v", name, err)
		}
	}
	for _, name := range []string{"", "bad name", "other", " admin"} {
		if err := ValidateLoginName(ctx, db, 1, name); err == nil {
			t.Fatalf("invalid account %q accepted", name)
		}
	}
	name := "isredjiang@outlook.com"
	if err := SaveProfile(ctx, db, 1, Profile{Loginname: &name, Username: "管理员", Phone: "12345"}); err != nil {
		t.Fatal(err)
	}
	value, err := db.GetValue(ctx, `SELECT loginname FROM users WHERE id=1`)
	if err != nil || value.String() != name {
		t.Fatalf("login name not saved: %v %v", value, err)
	}
	phone, err := db.GetValue(ctx, `SELECT mobile FROM users WHERE id=1`)
	if err != nil || phone.String() != "12345" {
		t.Fatalf("phone not preserved: %v %v", phone, err)
	}
	duplicate := "other"
	if err = SaveProfile(ctx, db, 1, Profile{Loginname: &duplicate}); err == nil {
		t.Fatal("duplicate account accepted")
	}
	value, err = db.GetValue(ctx, `SELECT loginname FROM users WHERE id=1`)
	if err != nil || value.String() != name {
		t.Fatal("failed save changed login")
	}
}
