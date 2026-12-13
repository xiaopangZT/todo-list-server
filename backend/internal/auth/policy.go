package auth

import (
	_ "embed"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	UsernameMinLen = 3
	UsernameMaxLen = 32
	PasswordMinLen = 8
	PasswordMaxLen = 128 // generous; only guards against abusive input
)

// PolicyError is a validation failure that is safe to show to the user.
type PolicyError struct {
	Code    string
	Message string
}

func (e *PolicyError) Error() string { return e.Code }

//go:embed common_passwords.txt
var commonPasswordsRaw string

var commonPasswords = func() map[string]struct{} {
	m := make(map[string]struct{})
	for _, line := range strings.Split(commonPasswordsRaw, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			m[line] = struct{}{}
		}
	}
	return m
}()

// ValidateUsername enforces 3-32 characters (not bytes) with no surrounding
// whitespace or control characters.
func ValidateUsername(username string) error {
	n := utf8.RuneCountInString(username)
	invalid := func(msg string) error { return &PolicyError{"username_invalid", msg} }
	if n < UsernameMinLen || n > UsernameMaxLen {
		return invalid("用户名需要 3 到 32 个字符")
	}
	if strings.TrimSpace(username) != username {
		return invalid("用户名开头和结尾不能有空格")
	}
	for _, r := range username {
		if unicode.IsControl(r) || !utf8.ValidRune(r) {
			return invalid("用户名包含不允许的字符")
		}
	}
	return nil
}

// ValidatePassword enforces length bounds and rejects very common passwords.
func ValidatePassword(username, password string) error {
	n := utf8.RuneCountInString(password)
	if n < PasswordMinLen {
		return &PolicyError{"password_too_short", "密码至少需要 8 位"}
	}
	if n > PasswordMaxLen {
		return &PolicyError{"password_too_long", "密码不能超过 128 位"}
	}
	lower := strings.ToLower(password)
	_, common := commonPasswords[lower]
	if common || lower == strings.ToLower(username) || allSameRune(lower) {
		return &PolicyError{"password_too_common", "这个密码太常见了，容易被猜中，请换一个"}
	}
	return nil
}

func allSameRune(s string) bool {
	first, _ := utf8.DecodeRuneInString(s)
	for _, r := range s {
		if r != first {
			return false
		}
	}
	return true
}
