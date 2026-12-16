package server

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"reflect"
	"strings"
	"time"

	"github.com/dop251/goja"
	"zerotier-zui/web"
)

type flowRule map[string]any

type flowPolicy struct {
	Rules        []flowRule `json:"rules"`
	Capabilities []struct {
		ID      int        `json:"id"`
		Default bool       `json:"default"`
		Rules   []flowRule `json:"rules"`
	} `json:"capabilities"`
	Tags []struct {
		ID      int  `json:"id"`
		Default *int `json:"default"`
	} `json:"tags"`
}

var defaultFlow = string(web.MustReadAsset("rules/default.flow"))

var flowProgram = goja.MustCompile("zerotier-rule-compiler/rule-compiler.js",
	`"use strict"; const exports = {}, console = {log() {}};`+"\n"+string(web.MustReadAsset("rules/rule-compiler.js"))+`
	function render(source) {
		const rules = [], caps = Object.create(null), tags = Object.create(null);
		const error = exports.compile(source, rules, caps, tags);
		const byID = (a,b) => a.id-b.id;
		return JSON.stringify({error,policy:{rules,capabilities:Object.values(caps).sort(byID),
			tags:Object.values(tags).sort(byID).map(t=>({id:t.id,default:t.default == null ? null:t.default}))}});
	}`, false)

func compileFlow(source string) (flowPolicy, error) {
	var result struct {
		Error  []json.RawMessage
		Policy flowPolicy
	}
	vm := goja.New()
	// Macro expansion is recursive. Bound work before submitting to the controller.
	vm.SetMaxCallStackSize(512)
	timer := time.AfterFunc(2*time.Second, func() { vm.Interrupt("flow rule compilation timed out") })
	defer timer.Stop()
	if _, err := vm.RunProgram(flowProgram); err != nil {
		return result.Policy, err
	}
	fn, _ := goja.AssertFunction(vm.Get("render"))
	value, err := fn(goja.Undefined(), vm.ToValue(source))
	if err != nil {
		return result.Policy, &httpError{400, fmt.Sprintf("Cannot compile flow rules: %v", err)}
	}
	if err = json.Unmarshal([]byte(value.String()), &result); err != nil {
		return result.Policy, err
	}
	if len(result.Error) == 3 {
		var line, column int
		var message string
		if err = json.Unmarshal(result.Error[0], &line); err != nil {
			return result.Policy, err
		}
		if err = json.Unmarshal(result.Error[1], &column); err != nil {
			return result.Policy, err
		}
		if err = json.Unmarshal(result.Error[2], &message); err != nil {
			return result.Policy, err
		}
		if line == 1 {
			column++
		}
		return result.Policy, &httpError{400, fmt.Sprintf("Line %d, column %d: %s", max(1, line), max(1, column), message)}
	}
	return result.Policy, nil
}

// ZeroTier canonicalizes addresses and adds a zero flags field to forwarding actions.
func (p flowPolicy) canonicalize() {
	clean := func(rules []flowRule) {
		for _, rule := range rules {
			if prefix, ok := rule["ip"].(string); ok {
				if ip, err := netip.ParsePrefix(prefix); err == nil {
					rule["ip"] = ip.String()
				}
			}
			for _, field := range []string{"address", "zt", "mac"} {
				if value, ok := rule[field].(string); ok {
					rule[field] = strings.ToLower(value)
				}
			}
			switch rule["type"] {
			case "ACTION_REDIRECT", "ACTION_WATCH", "ACTION_TEE":
				if rule["flags"] == nil {
					rule["flags"] = float64(0)
				}
			}
		}
	}
	clean(p.Rules)
	for _, cap := range p.Capabilities {
		clean(cap.Rules)
	}
}
func (p flowPolicy) matches(other flowPolicy) bool {
	p.canonicalize()
	other.canonicalize()
	return reflect.DeepEqual(p, other)
}
