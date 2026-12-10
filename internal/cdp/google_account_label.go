package cdp

import (
	"regexp"
	"strings"
)

// Google 头像按钮的无障碍文字形如「Google 账号：姓名 (邮箱)」。前缀必须带冒号，
// 避免把「Google 账号帮助中心」之类的按钮文案当成账号名。
var (
	googleAccountLabelPrefix = regexp.MustCompile(`(?i)^google\s*(?:account|账号|帐号|账户|帐户|帳戶|帳號)\s*[:：]\s*`)
	googleAccountLabelEmail  = regexp.MustCompile(`^(.*?)\s*[(（]\s*([^\s@()（）]+@[^\s@()（）]+\.[^\s@()（）]+)\s*[)）]$`)
)

// IsGoogleAccountLabel 报告 s 是否仍是未解析的 Google 账号按钮文字。
func IsGoogleAccountLabel(s string) bool {
	return googleAccountLabelPrefix.MatchString(strings.TrimSpace(s))
}

// googleAccountLabelName 从「Google 账号：姓名 (邮箱)」中取出姓名，没有姓名时取邮箱；
// 不是这种格式时原样返回。
func googleAccountLabelName(s string) string {
	loc := googleAccountLabelPrefix.FindStringIndex(s)
	if loc == nil {
		return s
	}
	rest := strings.TrimSpace(s[loc[1]:])
	if m := googleAccountLabelEmail.FindStringSubmatch(rest); m != nil {
		if name := strings.TrimSpace(m[1]); name != "" {
			return name
		}
		return m[2]
	}
	return rest
}
