package main

import "testing"

// Xóa nhân vật: phải đúng cả email lẫn mật khẩu; tài khoản Google chưa có mật khẩu chỉ kiểm email.
func TestCheckDeleteVerify(t *testing.T) {
	s := &server{keys: &keyring{pepper: []byte("pepper-test")}}
	hash, err := s.keys.hashPassword("matkhau1")
	if err != nil {
		t.Fatal(err)
	}
	withPassword := accountRow{Email: "Hiep@Example.com", PasswordHash: hash}
	googleOnly := accountRow{Email: "g@example.com"}
	cases := []struct {
		name            string
		a               accountRow
		email, password string
		want            error
	}{
		{"đúng cả hai", withPassword, "Hiep@Example.com", "matkhau1", nil},
		{"email khác hoa thường + thừa cách", withPassword, "  hiep@example.com ", "matkhau1", nil},
		{"sai email", withPassword, "khac@example.com", "matkhau1", errDeleteVerify},
		{"thiếu email", withPassword, "", "matkhau1", errDeleteVerify},
		{"sai mật khẩu", withPassword, "hiep@example.com", "sai", errDeleteVerify},
		{"thiếu mật khẩu", withPassword, "hiep@example.com", "", errDeleteVerify},
		{"Google: đúng email", googleOnly, "g@example.com", "", nil},
		{"Google: sai email", googleOnly, "x@example.com", "", errDeleteVerifyEmail},
		{"tài khoản không có email", accountRow{}, "", "", errDeleteVerifyEmail},
	}
	for _, c := range cases {
		if got := s.checkDeleteVerify(c.a, c.email, c.password); got != c.want {
			t.Errorf("%s: được %v, cần %v", c.name, got, c.want)
		}
	}
}
