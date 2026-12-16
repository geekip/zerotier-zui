package server

import (
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
)

const ztNetworks = "/controller/network"

type networkAPI struct {
	db *sql.DB
	zt func(method, path string, input, output any) error
	mu *sync.Mutex // Coordinate ZUI read-modify-write operations with metadata updates and cleanup.
}

func (a *App) registerNetworks(m *http.ServeMux) {
	api := &networkAPI{db: a.DB, zt: a.zt, mu: &a.serviceMu}
	api.register(m)
}

func (api *networkAPI) register(m *http.ServeMux) {
	on := func(pattern string, h func(http.ResponseWriter, *http.Request) error) {
		m.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			for key, n := range map[string]int{"net": 16, "node": 10} {
				if id := r.PathValue(key); id != "" {
					if !hexID(id, n) {
						fail(w, &httpError{400, "Invalid " + key + " ID"})
						return
					}
					r.SetPathValue(key, strings.ToLower(id))
				}
			}
			api.mu.Lock()
			defer api.mu.Unlock()
			if err := h(w, r); err != nil {
				fail(w, err)
			}
		})
	}
	on("GET /api/networks", api.list)
	on("POST /api/networks", api.create)
	on("PATCH /api/networks/{net}", api.patch)
	on("DELETE /api/networks/{net}", api.remove)
	on("POST /api/networks/{net}/members", api.member)
	on("PATCH /api/networks/{net}/members/{node}", api.member)
	on("DELETE /api/networks/{net}/members/{node}", api.member)
	on("PUT /api/networks/{net}/rules", api.rules)
	on("PUT /api/networks/{net}/rules/source", api.rules)
}

func hexID(s string, n int) bool {
	if len(s) != n {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}
func emptySlice[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
func missingZT(err error) bool {
	var e *httpError
	return errors.As(err, &e) && e.Status == http.StatusNotFound
}

type ztRoute struct {
	Target string `json:"target"`
	Via    string `json:"via"`
}
type ipPool struct {
	Start string `json:"start"`
	End   string `json:"end"`
}
type ztPool struct {
	Start string `json:"ipRangeStart"`
	End   string `json:"ipRangeEnd"`
}
type ztDNS struct {
	Domain  string   `json:"domain"`
	Servers []string `json:"servers"`
}

// The service API uses [] when DNS has never been configured.
func (d *ztDNS) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '[' {
		var list []json.RawMessage
		if err := json.Unmarshal(data, &list); err != nil {
			return err
		}
		if len(list) != 0 {
			return errors.New("unexpected ZeroTier DNS array")
		}
		*d = ztDNS{}
		return nil
	}
	type plain ztDNS
	return json.Unmarshal(data, (*plain)(d))
}

type ztNetwork struct {
	flowPolicy
	ID, Name                   string
	Private, EnableBroadcast   bool
	MulticastLimit, MTU        int
	Routes                     []ztRoute
	DNS                        ztDNS
	IPAssignmentPools          []ztPool
	V4AssignMode, V6AssignMode map[string]bool
}
type ztMember struct {
	ID, Name                      string
	Authorized                    *bool
	ActiveBridge, NoAutoAssignIps bool
	IPAssignments                 []string
	VMajor, VMinor, VRev          *int
}
type peerPath struct {
	Address   string `json:"address"`
	Active    bool   `json:"active"`
	Preferred bool   `json:"preferred"`
}
type ztPeer struct {
	Address      string     `json:"address"`
	Latency      int        `json:"latency"`
	Version      string     `json:"version"`
	VersionMajor int        `json:"versionMajor"`
	Paths        []peerPath `json:"paths"`
}
type metadata struct {
	description string
	source      *string
}

func (api *networkAPI) list(w http.ResponseWriter, r *http.Request) error {
	var ids []string
	if err := api.zt("GET", ztNetworks, nil, &ids); err != nil {
		return err
	}
	rows, err := api.db.Query("SELECT id,description,rules_source FROM network_meta")
	if err != nil {
		return err
	}
	meta := map[string]metadata{}
	for rows.Next() {
		var id string
		var note metadata
		if err := rows.Scan(&id, &note.description, &note.source); err != nil {
			rows.Close()
			return err
		}
		meta[id] = note
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var status struct{ Address, Version string }
	// A failed status read removes the observed local version; network data may still be available.
	if err := api.zt("GET", "/status", nil, &status); err != nil {
		status.Address = ""
		status.Version = ""
	}
	var peers []ztPeer
	available := api.zt("GET", "/peer", nil, &peers) == nil
	members := map[string]bool{}
	nets := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		if !hexID(id, 16) {
			return errors.New("ZeroTier returned an invalid network ID")
		}
		path := ztNetworks + "/" + id
		var nw ztNetwork
		if err := api.zt("GET", path, nil, &nw); err != nil {
			if missingZT(err) {
				continue
			}
			return err
		}
		var revisions map[string]int
		if err := api.zt("GET", path+"/member", nil, &revisions); err != nil {
			return err
		}
		nodes := make([]map[string]any, 0, len(revisions))
		for _, node := range slices.Sorted(maps.Keys(revisions)) {
			if !hexID(node, 10) {
				return errors.New("ZeroTier returned an invalid member ID")
			}
			var m ztMember
			if err := api.zt("GET", path+"/member/"+node, nil, &m); err != nil {
				if missingZT(err) {
					continue
				}
				return err
			}
			members[node] = true
			nodes = append(nodes, map[string]any{"id": node, "name": m.Name, "authorized": m.Authorized, "bridge": m.ActiveBridge, "autoIp": !m.NoAutoAssignIps,
				"ips": emptySlice(m.IPAssignments), "vMajor": m.VMajor, "vMinor": m.VMinor, "vRev": m.VRev})
		}
		note := meta[id]
		delete(meta, id)
		changed := false
		if note.source != nil {
			policy, err := compileFlow(*note.source)
			if err != nil {
				return fmt.Errorf("read saved flow rules for %s: %w", id, err)
			}
			changed = !policy.matches(nw.flowPolicy)
		}
		pools := make([]ipPool, 0, len(nw.IPAssignmentPools))
		for _, p := range nw.IPAssignmentPools {
			pools = append(pools, ipPool{p.Start, p.End})
		}
		nets = append(nets, map[string]any{"id": id, "name": nw.Name, "private": nw.Private, "description": note.description, "icon": "network",
			"mtu": nw.MTU, "broadcast": nw.EnableBroadcast, "multicastLimit": nw.MulticastLimit, "dnsDomain": nw.DNS.Domain, "dnsServers": emptySlice(nw.DNS.Servers),
			"routes": emptySlice(nw.Routes), "pools": pools, "v4": nw.V4AssignMode["zt"], "v6": nw.V6AssignMode["zt"], "sixplane": nw.V6AssignMode["6plane"],
			"rfc4193": nw.V6AssignMode["rfc4193"], "members": nodes, "rulesSource": note.source, "rulesChanged": changed})
	}
	// An authoritative list only establishes deletion for networks owned by this controller.
	if hexID(status.Address, 10) {
		for id := range meta {
			if strings.HasPrefix(id, status.Address) {
				if _, err := api.db.Exec("DELETE FROM network_meta WHERE id=?", id); err != nil {
					return err
				}
			}
		}
	}
	seen := map[string]ztPeer{}
	if available {
		for _, peer := range peers {
			if members[peer.Address] {
				peer.Paths = emptySlice(peer.Paths)
				seen[peer.Address] = peer
			}
		}
	}
	send(w, 200, map[string]any{"networks": nets, "available": available, "peers": seen, "version": status.Version})
	return nil
}

func (api *networkAPI) create(w http.ResponseWriter, r *http.Request) error {
	var input struct {
		Name, Description string
		Private           *bool
	}
	if !decode(w, r, &input) {
		return nil
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return &httpError{400, "Network name is required"}
	}
	policy, err := compileFlow(defaultFlow)
	if err != nil {
		return err
	}
	var status struct{ Address string }
	if err := api.zt("GET", "/status", nil, &status); err != nil {
		return err
	}
	if !hexID(status.Address, 10) {
		return errors.New("ZeroTier did not report a valid controller ID")
	}
	isPrivate := input.Private == nil || *input.Private
	payload := map[string]any{"name": name, "private": isPrivate, "mtu": 2800, "enableBroadcast": true, "multicastLimit": 32,
		"dns": ztDNS{"home.arpa", []string{}}, "rules": policy.Rules, "capabilities": policy.Capabilities, "tags": policy.Tags}
	var created struct{ ID string }
	if err := api.zt("POST", ztNetworks+"/"+status.Address+"______", payload, &created); err != nil {
		return err
	}
	if !hexID(created.ID, 16) {
		return errors.New("ZeroTier did not return the created network ID")
	}
	description := strings.TrimSpace(input.Description)
	_, err = api.db.Exec("INSERT INTO network_meta(id,description,rules_source) VALUES (?,?,?) ON CONFLICT(id) DO UPDATE SET description=excluded.description,rules_source=excluded.rules_source", created.ID, description, defaultFlow)
	part := "source"
	if description != "" {
		part = "metadata"
	}
	writeNetworkResult(w, 201, created.ID, part, err)
	return nil
}

func writeNetworkResult(w http.ResponseWriter, status int, id, partial string, err error) {
	result := map[string]any{"id": id}
	if err != nil {
		result["partial"] = partial
		result["message"] = localizedText(w, err.Error())
	}
	send(w, status, result)
}

func (api *networkAPI) remove(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("net")
	if err := api.zt("DELETE", ztNetworks+"/"+id, nil, nil); err != nil {
		return err
	}
	_, err := api.db.Exec("DELETE FROM network_meta WHERE id=?", id)
	writeNetworkResult(w, 200, id, "metadata", err)
	return nil
}

func plainIP(s string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(s)
	return addr, err == nil && addr.Zone() == ""
}
