package server

// English messages are the API defaults and double as catalog keys, as in ProbeX.
var requestMessagesZh = map[string]string{
	"Sign in to continue":                       "请先登录。",
	"Incorrect password":                        "管理密码不正确。",
	"Provide either password or code":           "请提供管理密码或验证码其中一项。",
	"Login challenge expired":                   "登录验证已过期，请重新登录。",
	"Invalid or already used verification code": "验证码无效或已使用。",
	"Too many attempts. Try again in a minute.": "尝试次数过多，请在一分钟后重试。",
	"Incorrect current password":                "当前管理密码不正确。",
	"New password is required":                  "请输入新密码。",
	"Two-step verification state changed":       "两步验证状态已更改，请刷新后重试。",
	"Expected a single JSON document":           "请求体只能包含一份 JSON 文档。",
	"Not Found":                                 "找不到请求的资源。",
	"Method Not Allowed":                        "该资源不支持此请求方法。",
	"Cross-origin request blocked":              "跨来源请求已被阻止。",
}
