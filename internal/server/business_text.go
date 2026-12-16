package server

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"zerotier-zui/web"
)

// English is the native language of the service and the ZeroTier rule compiler.
// Translate only the messages shown to the administrator at the HTTP boundary.
var businessChinese = map[string]string{
	"Invalid net ID":                       "网络 ID 无效。",
	"Invalid node ID":                      "节点 ID 无效。",
	"Network name is required":             "请输入网络名称。",
	"MTU must be 1280–10000":               "MTU 必须在 1280 到 10000 之间。",
	"Multicast limit must be non-negative": "多播接收者限制不能为负数。",
	"Next hop must be an IP of the destination's address family":                   "下一跳与目标网段必须使用相同的 IP 版本。",
	"Use pools or per-family ranges, not both":                                     "地址池和按 IP 版本指定的地址范围只能提交一种。",
	"Flow rule source is required":                                                 "请填写规则原文。",
	"Active flow rules have changed; the source no longer matches":                 "当前生效的规则已改变，与规则原文不一致。",
	"Member ID must contain ten hexadecimal digits":                                "节点 ID 必须是 10 位十六进制数字。",
	"Member ID is read-only":                                                       "节点 ID 为只读。",
	"Member already exists":                                                        "节点已存在。",
	"Authorization is automatic on a public network":                               "公开网络会自动授权节点。",
	"unexpected ZeroTier DNS array":                                                "ZeroTier 返回了无法识别的 DNS 配置。",
	"ZeroTier returned an invalid network ID":                                      "ZeroTier 返回的网络 ID 无效。",
	"ZeroTier returned an invalid member ID":                                       "ZeroTier 返回的节点 ID 无效。",
	"ZeroTier did not report a valid controller ID":                                "ZeroTier 未返回有效的控制器 ID。",
	"ZeroTier did not return the created network ID":                               "ZeroTier 未返回新建网络的 ID。",
	"invalid zerotier-one.port":                                                    "zerotier-one.port 中的端口无效。",
	"local.conf must contain a JSON object":                                        "local.conf 必须包含一个 JSON 对象。",
	"local.conf settings must be a JSON object":                                    "local.conf 中的 settings 必须是 JSON 对象。",
	"invalid local.conf settings.primaryPort":                                      "local.conf 中的 settings.primaryPort 无效。",
	"invalid zerotier-one.pid":                                                     "zerotier-one.pid 中的进程 ID 无效。",
	"PID does not belong to the configured ZeroTier executable":                    "此进程 ID 与配置的 ZeroTier 程序不符。",
	"PID uses a different ZeroTier home directory":                                 "该 ZeroTier 进程使用了其他运行目录。",
	"Invalid page title, path, port or session duration":                           "页面标题、路径、端口或会话有效期无效。",
	"systemd and the ZeroTier PID file identify different processes":               "systemd 与 ZeroTier 的 PID 文件指向不同的进程。",
	"cannot verify the configured ZeroTier home against the systemd unit override": "无法确认 systemd 单元使用了配置的 ZeroTier 运行目录。",
	"ZeroTier did not stop before the timeout":                                     "等待 ZeroTier 停止超时。",
	"Unknown ZeroTier action":                                                      "未知的 ZeroTier 服务操作。",
	"Unknown ZUI action":                                                           "未知的 ZUI 服务操作。",
	"ZeroTier API is running but its PID could not be verified":                    "ZeroTier API 正在运行，但无法核实其进程 ID。",
	"ZeroTier PID changed before stopping":                                         "停止之前，ZeroTier 的进程 ID 已改变。",
	"invalid public root identity":                                                 "根节点的公共身份无效。",
	"invalid root node address":                                                    "根节点地址无效。",
	"invalid root public key":                                                      "根节点公钥无效。",
	"a Planet requires one to four roots":                                          "Planet 需要 1 至 4 个根节点。",
	"duplicate root node address":                                                  "根节点地址重复。",
	"each root requires 1 to 32 endpoints":                                         "每个根节点需要 1 至 32 个端点。",
	"invalid Planet signing key length":                                            "Planet 签名密钥长度无效。",
	"invalid ZeroTier Planet file":                                                 "ZeroTier Planet 文件无效。",
	"invalid Planet file type or size":                                             "Planet 文件类型或大小无效。",
	"identity.public is not a public ZeroTier identity":                            "identity.public 没有包含有效的 ZeroTier 公共身份。",
	"ZeroTier working directory is unavailable":                                    "ZeroTier 运行目录不可用。",
	"The signing key for this custom Planet is missing":                            "缺少此自定义 Planet 的签名密钥。",
	"The signing key does not match this custom Planet":                            "签名密钥与此自定义 Planet 不匹配。",
	"Planet file not found":                                                        "找不到可下载的 Planet 文件。",
	"invalid server title, bind, web_port or session_hours":                        "服务标题、监听地址、Web 端口或会话有效期无效。",
	"ZeroTier paths cannot contain only whitespace":                                "ZeroTier 路径不能仅包含空白字符。",
	"security.password must contain a non-whitespace character":                    "security.password 必须包含非空白字符。",
	"invalid totp_secret":                                                          "两步验证密钥无效。",
	"invalid last_step":                                                            "上次使用的验证码时间步无效。",
}

// Values supplied by a user or controller (including invalid values) stay verbatim.
var businessValuePrefixes = map[string]string{
	"Invalid route destination: ":      "路由目标网段无效：",
	"Invalid IP assignment range: ":    "IP 分配范围无效：",
	"Invalid DNS server: ":             "DNS 服务器地址无效：",
	"Invalid or duplicate member IP: ": "节点 IP 地址无效或重复：",
	"invalid ZeroTier pool address ":   "ZeroTier 地址池中的地址无效：",
	"invalid root endpoint ":           "根节点端点无效：",
}

// Underlying errors can themselves be messages from ZUI (or native system details).
var businessErrorPrefixes = map[string]string{
	"ZeroTier listening port: ":        "无法读取 ZeroTier 监听端口：",
	"ZeroTier authentication token: ":  "无法读取 ZeroTier 认证令牌：",
	"ZeroTier API: ":                   "无法访问 ZeroTier API：",
	"Invalid ZeroTier API response: ":  "ZeroTier API 响应无效：",
	"inspect zerotier-one.service: ":   "无法读取 zerotier-one.service 的状态：",
	"ZeroTier did not become ready: ":  "等待 ZeroTier 就绪超时：",
	"ZeroTier exited during startup: ": "ZeroTier 在启动过程中退出：",
	"Cannot compile flow rules: ":      "无法编译流量规则：",
	"systemctl start: ":                "通过 systemctl 启动 ZeroTier 失败：",
	"systemctl stop: ":                 "通过 systemctl 停止 ZeroTier 失败：",
	"systemctl restart: ":              "通过 systemctl 重启 ZeroTier 失败：",
}

var ruleLocation = regexp.MustCompile(`^Line ([0-9]+), column ([0-9]+): (.+)$`)
var daemonHTTPStatus = regexp.MustCompile(`^ZeroTier ([A-Z]+) (\S+) returned HTTP ([0-9]+)$`)

var compilerChinese = func() map[string]string {
	// Built from the same compiler diagnostics catalogs used by the CodeMirror editor.
	var messages map[string]string
	if err := json.Unmarshal(web.MustReadAsset("rules/diagnostics.zh.json"), &messages); err != nil {
		panic(err)
	}
	return messages
}()

func businessText(english string) (string, bool) {
	if text, ok := businessChinese[english]; ok {
		return text, true
	}
	for prefix, text := range businessValuePrefixes {
		if value, ok := strings.CutPrefix(english, prefix); ok {
			return text + value, true
		}
	}
	for prefix, text := range businessErrorPrefixes {
		if detail, ok := strings.CutPrefix(english, prefix); ok {
			if translated, ok := businessText(detail); ok {
				detail = translated
			}
			return text + detail, true
		}
	}
	if m := ruleLocation.FindStringSubmatch(english); m != nil {
		return fmt.Sprintf("第 %s 行，第 %s 列：%s", m[1], m[2], chineseRuleDiagnostic(m[3])), true
	}
	if m := daemonHTTPStatus.FindStringSubmatch(english); m != nil {
		return fmt.Sprintf("ZeroTier 的 %s %s 请求返回 HTTP %s。", m[1], m[2], m[3]), true
	}
	if rest, ok := strings.CutPrefix(english, "read saved flow rules for "); ok {
		id, detail, _ := strings.Cut(rest, ": ")
		if translated, ok := businessText(detail); ok {
			detail = translated
		}
		return "读取网络 " + id + " 已保存的规则失败：" + detail, true
	}
	if path, ok := strings.CutSuffix(english, " is not a regular file"); ok {
		return "该路径不是普通文件：" + path, true
	}
	return "", false
}

func chineseRuleDiagnostic(message string) string {
	if translated, ok := compilerChinese[message]; ok {
		return translated
	}
	if name, ok := strings.CutPrefix(message, `Unrecognized match type "`); ok {
		if name, ok = strings.CutSuffix(name, `".`); ok {
			return strings.ReplaceAll(compilerChinese[`Unrecognized match type "{name}".`], "{name}", name)
		}
	}
	if detail, ok := strings.CutPrefix(message, "Unexpected exception: "); ok {
		return "规则编译器异常：" + detail
	}
	return message
}
