package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

const testNetworkID = "00aa00bb01123456"

func networkTestAPI(t *testing.T, request func(string, string, any, any) error) (*sql.DB, *http.ServeMux) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("CREATE TABLE network_meta(id TEXT PRIMARY KEY, description TEXT NOT NULL DEFAULT '', rules_source TEXT)"); err != nil {
		t.Fatal(err)
	}
	api := &networkAPI{db: db, zt: request, mu: &sync.Mutex{}}
	m := http.NewServeMux()
	api.register(m)
	return db, m
}
func networkCall(t *testing.T, m *http.ServeMux, method, path, body string, want int) map[string]any {
	t.Helper()
	r := httptest.NewRequest(method, "/api/networks"+path, strings.NewReader(body))
	w := httptest.NewRecorder()
	m.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body.String())
	}
	var result map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}
func TestNetworkPersistenceAndObservation(t *testing.T) {
	const node = "abcd012345"
	policy, err := compileFlow("accept;")
	if err != nil {
		t.Fatal(err)
	}
	peerReads := 0
	unavailable := false
	listErr := false
	present := true
	db, m := networkTestAPI(t, func(method, path string, input, output any) error {
		var value any
		switch path {
		case "/status":
			value = map[string]any{"address": testNetworkID[:10], "version": "1.16.2"}
		case "/peer":
			peerReads++
			if unavailable {
				return errors.New("peer unavailable")
			}
			value = []map[string]any{{"address": node, "versionMajor": 1, "latency": 17, "paths": []any{}}}
		case ztNetworks:
			if listErr {
				return errors.New("controller unavailable")
			}
			if present {
				value = []string{testNetworkID}
			} else {
				value = []string{}
			}
		case ztNetworks + "/" + testNetworkID:
			value = map[string]any{"id": testNetworkID, "private": true, "name": "Test", "dns": []any{}, "routes": []ztRoute{{"10.0.0.0/24", ""}}, "rules": policy.Rules, "capabilities": policy.Capabilities, "tags": policy.Tags}
		case ztNetworks + "/" + testNetworkID + "/member":
			value = map[string]int{node: 1}
		case ztNetworks + "/" + testNetworkID + "/member/" + node:
			value = map[string]any{"id": node, "vMajor": 1}
		default:
			t.Fatalf("unexpected %s %s", method, path)
		}
		b, err := json.Marshal(value)
		if err != nil {
			return err
		}
		return json.Unmarshal(b, output)
	})
	snap := networkCall(t, m, "GET", "", "", 200)
	if len(snap["networks"].([]any)) != 1 || !snap["available"].(bool) || peerReads != 1 {
		t.Fatalf("unexpected snapshot: %v", snap)
	}
	var count int
	checkRows := func(want int) {
		t.Helper()
		if err := db.QueryRow("SELECT count(*) FROM network_meta").Scan(&count); err != nil || count != want {
			t.Fatalf("metadata count %d want %d, err=%v", count, want, err)
		}
	}
	checkRows(0)
	unavailable = true
	networkCall(t, m, "PATCH", "/"+testNetworkID, `{"description":"memo"}`, 200)
	snap = networkCall(t, m, "GET", "", "", 200)
	if snap["available"].(bool) || len(snap["peers"].(map[string]any)) != 0 {
		t.Fatal(snap)
	}
	checkRows(1)
	networkCall(t, m, "PATCH", "/"+testNetworkID, `{"description":""}`, 200)
	checkRows(0)
	networkCall(t, m, "PUT", "/"+testNetworkID+"/rules/source", `{"source":"# original\naccept;"}`, 200)
	checkRows(1)
	networkCall(t, m, "PUT", "/"+testNetworkID+"/rules/source", `{"source":"drop;"}`, 409)
	policy, _ = compileFlow("drop;")
	snap = networkCall(t, m, "GET", "", "", 200)
	nw := snap["networks"].([]any)[0].(map[string]any)
	if nw["rulesChanged"] != true || nw["rulesSource"] != "# original\naccept;" {
		t.Fatal(nw)
	}
	listErr = true
	networkCall(t, m, "GET", "", "", 500)
	checkRows(1)
	listErr = false
	present = false
	networkCall(t, m, "GET", "", "", 200)
	checkRows(0)
}

func TestControllerPatchPreservesUneditedFields(t *testing.T) {
	current := ztNetwork{
		IPAssignmentPools: []ztPool{{"10.0.0.1", "10.0.0.2"}, {"fd00::1", "fd00::4"}},
		V6AssignMode:      map[string]bool{"zt": true, "6plane": true, "rfc4193": true},
		DNS:               ztDNS{"old.local", []string{"1.1.1.1"}},
	}
	var patch networkPatch
	if err := json.Unmarshal([]byte(`{"v6":false,"pools4":[],"dnsDomain":"new.local"}`), &patch); err != nil {
		t.Fatal(err)
	}
	out, err := patch.controllerFields(current)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 3 || !slices.Equal(out["ipAssignmentPools"].([]ztPool), current.IPAssignmentPools[1:]) {
		t.Fatal(out)
	}
	mode := out["v6AssignMode"].(map[string]bool)
	if mode["zt"] || !mode["6plane"] || !mode["rfc4193"] {
		t.Fatal(mode)
	}
	if dns := out["dns"].(ztDNS); dns.Domain != "new.local" || dns.Servers[0] != "1.1.1.1" {
		t.Fatal(dns)
	}
	for _, body := range []string{`{"mtu":10001}`, `{"routes":[{"target":"10.0.0.0/8","via":"::1"}]}`, `{"pools4":[{"start":"10.0.0.5","end":"10.0.0.1"}]}`, `{"dnsServers":["bad"]}`} {
		var p networkPatch
		if err := json.Unmarshal([]byte(body), &p); err != nil {
			t.Fatal(err)
		}
		if _, err := p.controllerFields(current); err == nil {
			t.Errorf("invalid input accepted: %s", body)
		}
	}
}

func TestFlowCapabilitiesAndTags(t *testing.T) {
	p, err := compileFlow("cap ssh id 3 accept; ; tag dept id 7 default 0; accept tdiff dept 0;")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Capabilities) != 1 || p.Capabilities[0].ID != 3 || len(p.Capabilities[0].Rules) != 1 || p.Capabilities[0].Rules[0]["type"] != "ACTION_ACCEPT" {
		t.Fatalf("unexpected capability: %+v", p.Capabilities)
	}
	if len(p.Tags) != 1 || p.Tags[0].ID != 7 || p.Tags[0].Default == nil || *p.Tags[0].Default != 0 || len(p.Rules) != 2 || p.Rules[0]["type"] != "MATCH_TAGS_DIFFERENCE" {
		t.Fatalf("unexpected tag match: %+v, %+v", p.Tags, p.Rules)
	}
}

func TestFlowMACMatches(t *testing.T) {
	p, err := compileFlow("accept macsrc AA:BB:CC:DD:EE:FF and macdest 112233445566;")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rules) != 3 || p.Rules[0]["mac"] != "aa:bb:cc:dd:ee:ff" || p.Rules[1]["mac"] != "11:22:33:44:55:66" {
		t.Fatalf("MAC filters changed during compilation: %+v", p.Rules)
	}
}

func TestFlowValidationAndPartialWrite(t *testing.T) {
	posted := 0
	db, m := networkTestAPI(t, func(method, path string, in, out any) error {
		if method == "GET" {
			return nil
		}
		if method == "POST" {
			posted++
			p := in.(flowPolicy)
			if len(p.Rules) != 1 || p.Rules[0]["type"] != "ACTION_DROP" {
				t.Fatal(p)
			}
			return nil
		}
		t.Fatalf("unexpected %s %s", method, path)
		return nil
	})
	route := "/" + testNetworkID + "/rules"
	errBody := networkCall(t, m, "PUT", route, `{"source":"accept;\n  invalid;"}`, 400)
	if !strings.Contains(errBody["error"].(string), "Line 2, column 3:") || posted != 0 {
		t.Fatal(errBody, posted)
	}
	if _, err := db.Exec("CREATE TRIGGER reject_insert BEFORE INSERT ON network_meta BEGIN SELECT RAISE(ABORT,'disk error'); END"); err != nil {
		t.Fatal(err)
	}
	result := networkCall(t, m, "PUT", route, `{"source":"drop;"}`, 200)
	if posted != 1 || result["partial"] != "source" || result["id"] != testNetworkID {
		t.Fatal(result, posted)
	}
}

func TestConcurrentCollectionEdits(t *testing.T) {
	current := ztNetwork{
		Routes:            []ztRoute{{"10.0.0.0/8", ""}, {"172.16.0.0/12", ""}},
		IPAssignmentPools: []ztPool{{"10.0.0.1", "10.0.0.2"}, {"10.0.0.8", "10.0.0.9"}, {"fd00::1", "fd00::2"}},
		DNS:               ztDNS{"old.local", []string{"1.1.1.1", "9.9.9.9"}},
	}
	var p networkPatch
	err := json.Unmarshal([]byte(`{
		"base":{"routes":[{"target":"10.0.0.0/8","via":""}],"pools4":[{"start":"10.0.0.1","end":"10.0.0.2"}],"dnsServers":["1.1.1.1","192.0.2.24"]},
		"routes":[],"pools4":[{"start":"10.0.0.3","end":"10.0.0.5"}],"dnsServers":["192.0.2.24","8.8.8.8"]
	}`), &p)
	if err != nil {
		t.Fatal(err)
	}
	fields, err := p.controllerFields(current)
	if err != nil {
		t.Fatal(err)
	}
	routes := fields["routes"].([]map[string]any)
	if len(routes) != 1 || routes[0]["target"] != "172.16.0.0/12" {
		t.Fatal(routes)
	}
	if got := fields["ipAssignmentPools"].([]ztPool); !slices.Equal(got, []ztPool{{"10.0.0.8", "10.0.0.9"}, {"fd00::1", "fd00::2"}, {"10.0.0.3", "10.0.0.5"}}) {
		t.Fatal(got)
	}
	if got := fields["dns"].(ztDNS).Servers; !slices.Equal(got, []string{"9.9.9.9", "8.8.8.8"}) {
		t.Fatal(got)
	}
}

func TestMemberReadBeforeEditAndPublicAuthorization(t *testing.T) {
	exists, private := false, true
	var post map[string]any
	_, m := networkTestAPI(t, func(method, path string, in, out any) error {
		switch {
		case method == "GET" && path == ztNetworks+"/"+testNetworkID:
			out.(*ztNetwork).Private = private
		case method == "GET" && !exists:
			return &httpError{404, "member missing"}
		case method == "GET":
			out.(*ztMember).IPAssignments = []string{"10.0.0.1", "10.0.0.2"}
		case method == "POST":
			exists = true
			post = in.(map[string]any)
		case method == "DELETE":
			exists = false
		}
		return nil
	})
	path := "/" + testNetworkID + "/members"
	node := path + "/aabbccddee"
	networkCall(t, m, "PATCH", node, `{"authorized":true}`, 404)
	if post != nil {
		t.Fatal("stale edit recreated member")
	}
	networkCall(t, m, "POST", path, `{"id":"aabbccddee","name":"old","ips":["10.0.0.1"]}`, 201)
	networkCall(t, m, "POST", path, `{"id":"aabbccddee"}`, 409)
	networkCall(t, m, "PATCH", node, `{"ips":["10.0.0.3"],"base":{"ips":["10.0.0.1"]}}`, 200)
	if len(post) != 1 || !slices.Equal(post["ipAssignments"].([]string), []string{"10.0.0.2", "10.0.0.3"}) {
		t.Fatal(post)
	}
	private = false
	networkCall(t, m, "PATCH", node, `{"authorized":true}`, 400)
	networkCall(t, m, "DELETE", node, "", 200)
	networkCall(t, m, "POST", path, `{"id":"aabbccddee"}`, 201)
	if len(post) != 0 {
		t.Fatal("restored old member fields", post)
	}
}
