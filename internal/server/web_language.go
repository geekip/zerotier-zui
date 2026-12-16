package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"golang.org/x/text/language"
)

// A direct download can select a language in its URL; fetch requests send the
// current UI language in Accept-Language. Preferences are scoped to the request.
func setResponseLanguage(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Vary", "Accept-Language")
	selected := r.URL.Query().Get("lang")
	if selected != "zh" && selected != "en" {
		selected = "en"
		tags, _, _ := language.ParseAcceptLanguage(r.Header.Get("Accept-Language"))
		for _, tag := range tags {
			base, _ := tag.Base()
			if base.String() == "zh" || base.String() == "en" {
				selected = base.String()
				break
			}
		}
	}
	w.Header().Set("Content-Language", selected)
}

func localizedText(w http.ResponseWriter, english string) string {
	if english == "" || w.Header().Get("Content-Language") != "zh" {
		return english
	}
	if text, ok := requestMessagesZh[english]; ok {
		return text
	}
	if text, ok := businessText(english); ok {
		return text
	}
	// Keep the underlying filesystem or external service diagnostic available.
	return "操作失败：" + english
}

func invalidJSONMessage(w http.ResponseWriter, err error) string {
	if w.Header().Get("Content-Language") != "zh" {
		return "Invalid JSON: " + err.Error()
	}
	var syntax *json.SyntaxError
	var field *json.UnmarshalTypeError
	var tooLarge *http.MaxBytesError
	switch {
	case errors.Is(err, io.EOF):
		return "请求体中缺少 JSON 内容。"
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "JSON 请求体不完整。"
	case errors.As(err, &syntax):
		return fmt.Sprintf("JSON 语法有误（字节位置 %d）。", syntax.Offset)
	case errors.As(err, &field):
		if field.Field != "" {
			return fmt.Sprintf("JSON 字段 %q 的值类型不正确。", field.Field)
		}
		return "JSON 值的类型不正确。"
	case errors.As(err, &tooLarge):
		return fmt.Sprintf("JSON 请求体超过 %d 字节的限制。", tooLarge.Limit)
	default:
		if name, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
			return "JSON 含有未知字段 " + name + "。"
		}
		return "JSON 请求体无效：" + err.Error()
	}
}
