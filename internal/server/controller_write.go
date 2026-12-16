package server

import (
	"fmt"
	"net/http"
	"net/netip"
	"strings"
)

type networkPatch struct {
	Name, Description         *string
	Private, Broadcast        *bool
	MTU, MulticastLimit       *int
	Routes                    *[]ztRoute
	Pools, Pools4, Pools6     *[]ipPool
	V4, V6, RFC4193, Sixplane *bool
	DNSDomain                 *string
	DNSServers                *[]string
	Base                      struct {
		Routes         []ztRoute
		Pools4, Pools6 []ipPool
		DNSServers     []string
	}
}

// Carry the editor's additions and deletions onto the current controller array.
func mergeEdits[T comparable](current, base, edited []T) []T {
	if base == nil {
		return edited
	}
	old := make(map[T]bool, len(base))
	keep := make(map[T]bool, len(edited))
	for _, v := range base {
		old[v] = true
	}
	for _, v := range edited {
		keep[v] = true
	}
	out := make([]T, 0, len(current))
	seen := make(map[T]bool, len(current))
	for _, v := range current {
		if !old[v] || keep[v] {
			out = append(out, v)
			seen[v] = true
		}
	}
	for _, v := range edited {
		if !old[v] && !seen[v] {
			out = append(out, v)
			seen[v] = true
		}
	}
	return out
}

func changedField[T any](fields map[string]any, key string, value *T) {
	if value != nil {
		fields[key] = *value
	}
}

func (p networkPatch) controllerFields(current ztNetwork) (map[string]any, error) {
	fields := map[string]any{}
	if p.Name != nil {
		name := strings.TrimSpace(*p.Name)
		if name == "" {
			return nil, &httpError{400, "Network name is required"}
		}
		fields["name"] = name
	}
	if p.MTU != nil && (*p.MTU < 1280 || *p.MTU > 10000) {
		return nil, &httpError{400, "MTU must be 1280–10000"}
	}
	if p.MulticastLimit != nil && *p.MulticastLimit < 0 {
		return nil, &httpError{400, "Multicast limit must be non-negative"}
	}
	changedField(fields, "private", p.Private)
	changedField(fields, "enableBroadcast", p.Broadcast)
	changedField(fields, "mtu", p.MTU)
	changedField(fields, "multicastLimit", p.MulticastLimit)
	if p.Routes != nil {
		routes := make([]map[string]any, 0, len(*p.Routes))
		for _, r := range mergeEdits(current.Routes, p.Base.Routes, *p.Routes) {
			prefix, err := netip.ParsePrefix(r.Target)
			if err != nil {
				return nil, &httpError{400, "Invalid route destination: " + r.Target}
			}
			var via any
			if r.Via != "" {
				addr, ok := plainIP(r.Via)
				if !ok || addr.Is4() != prefix.Addr().Is4() {
					return nil, &httpError{400, "Next hop must be an IP of the destination's address family"}
				}
				via = addr.String()
			}
			routes = append(routes, map[string]any{"target": prefix.Masked().String(), "via": via})
		}
		fields["routes"] = routes
	}
	if p.Pools != nil || p.Pools4 != nil || p.Pools6 != nil {
		if p.Pools != nil && (p.Pools4 != nil || p.Pools6 != nil) {
			return nil, &httpError{400, "Use pools or per-family ranges, not both"}
		}
		currentPools := make([]ipPool, 0, len(current.IPAssignmentPools))
		byFamily := map[int][]ipPool{}
		for _, pool := range current.IPAssignmentPools {
			addr, ok := plainIP(pool.Start)
			if !ok {
				return nil, fmt.Errorf("invalid ZeroTier pool address %q", pool.Start)
			}
			pair := ipPool{pool.Start, pool.End}
			currentPools = append(currentPools, pair)
			byFamily[addr.BitLen()] = append(byFamily[addr.BitLen()], pair)
		}
		base := []ipPool{}
		edited := []ipPool{}
		for _, batch := range []struct {
			values *[]ipPool
			base   []ipPool
			bits   int
		}{{p.Pools, nil, 0}, {p.Pools4, p.Base.Pools4, 32}, {p.Pools6, p.Base.Pools6, 128}} {
			if batch.values == nil {
				continue
			}
			if batch.base == nil {
				batch.base = byFamily[batch.bits]
			}
			base = append(base, batch.base...)
			for _, pair := range *batch.values {
				start, ok := plainIP(pair.Start)
				end, endOK := plainIP(pair.End)
				if !ok || !endOK || start.BitLen() != end.BitLen() || start.Compare(end) > 0 || (batch.bits != 0 && start.BitLen() != batch.bits) {
					return nil, &httpError{400, "Invalid IP assignment range: " + pair.Start + " – " + pair.End}
				}
				edited = append(edited, ipPool{start.String(), end.String()})
			}
		}
		if p.Pools != nil {
			base = nil
		}
		pairs := mergeEdits(currentPools, base, edited)
		pools := make([]ztPool, 0, len(pairs))
		for _, pair := range pairs {
			pools = append(pools, ztPool{pair.Start, pair.End})
		}
		fields["ipAssignmentPools"] = pools
	}
	if p.V4 != nil {
		fields["v4AssignMode"] = map[string]bool{"zt": *p.V4}
	}
	if p.V6 != nil || p.RFC4193 != nil || p.Sixplane != nil {
		mode := current.V6AssignMode
		if mode == nil {
			mode = map[string]bool{}
		}
		if p.V6 != nil {
			mode["zt"] = *p.V6
		}
		if p.RFC4193 != nil {
			mode["rfc4193"] = *p.RFC4193
		}
		if p.Sixplane != nil {
			mode["6plane"] = *p.Sixplane
		}
		fields["v6AssignMode"] = mode
	}
	if p.DNSDomain != nil || p.DNSServers != nil {
		dns := current.DNS
		if p.DNSDomain != nil {
			dns.Domain = strings.TrimSpace(*p.DNSDomain)
		}
		if p.DNSServers != nil {
			for _, ip := range *p.DNSServers {
				if _, ok := plainIP(ip); !ok {
					return nil, &httpError{400, "Invalid DNS server: " + ip}
				}
			}
			dns.Servers = mergeEdits(dns.Servers, p.Base.DNSServers, *p.DNSServers)
		}
		dns.Servers = emptySlice(dns.Servers)
		fields["dns"] = dns
	}
	return fields, nil
}

func (api *networkAPI) patch(w http.ResponseWriter, r *http.Request) error {
	var p networkPatch
	if !decode(w, r, &p) {
		return nil
	}
	id := r.PathValue("net")
	path := ztNetworks + "/" + id
	var current ztNetwork
	// ZeroTier POST is an upsert. Confirm the target still exists before editing.
	if err := api.zt("GET", path, nil, &current); err != nil {
		return err
	}
	payload, err := p.controllerFields(current)
	if err != nil {
		return err
	}
	if len(payload) > 0 {
		if err := api.zt("POST", path, payload, nil); err != nil {
			return err
		}
	}
	if p.Description != nil {
		err = api.saveDescription(id, strings.TrimSpace(*p.Description))
	}
	writeNetworkResult(w, 200, id, "description", err)
	return nil
}

func (api *networkAPI) saveDescription(id, description string) error {
	if description != "" {
		_, err := api.db.Exec("INSERT INTO network_meta(id,description) VALUES(?,?) ON CONFLICT(id) DO UPDATE SET description=excluded.description", id, description)
		return err
	}
	tx, err := api.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("UPDATE network_meta SET description='' WHERE id=?", id); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM network_meta WHERE id=? AND rules_source IS NULL", id); err != nil {
		return err
	}
	return tx.Commit()
}

func (api *networkAPI) rules(w http.ResponseWriter, r *http.Request) error {
	var input struct{ Source *string }
	if !decode(w, r, &input) {
		return nil
	}
	if input.Source == nil {
		return &httpError{400, "Flow rule source is required"}
	}
	policy, err := compileFlow(*input.Source)
	if err != nil {
		return err
	}
	id := r.PathValue("net")
	path := ztNetworks + "/" + id
	var current ztNetwork
	if err := api.zt("GET", path, nil, &current); err != nil {
		return err
	}
	if strings.HasSuffix(r.URL.Path, "/source") {
		if !policy.matches(current.flowPolicy) {
			return &httpError{409, "Active flow rules have changed; the source no longer matches"}
		}
	} else {
		if err := api.zt("POST", path, policy, nil); err != nil {
			return err
		}
	}
	_, err = api.db.Exec("INSERT INTO network_meta(id,rules_source) VALUES(?,?) ON CONFLICT(id) DO UPDATE SET rules_source=excluded.rules_source", id, *input.Source)
	writeNetworkResult(w, 200, id, "source", err)
	return nil
}

type memberPatch struct {
	ID                         string
	Name                       *string
	Bridge, AutoIP, Authorized *bool
	IPs                        *[]string
	Base                       struct{ IPs []string }
}

func (api *networkAPI) member(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("net")
	networkPath := ztNetworks + "/" + id
	node := r.PathValue("node")
	if r.Method == "DELETE" {
		if err := api.zt("DELETE", networkPath+"/member/"+node, nil, nil); err != nil {
			return err
		}
		writeNetworkResult(w, 200, node, "", nil)
		return nil
	}
	var p memberPatch
	if !decode(w, r, &p) {
		return nil
	}
	create := r.Method == "POST"
	if create {
		node = strings.ToLower(p.ID)
		if !hexID(node, 10) {
			return &httpError{400, "Member ID must contain ten hexadecimal digits"}
		}
	} else if p.ID != "" && !strings.EqualFold(p.ID, node) {
		return &httpError{400, "Member ID is read-only"}
	}
	memberPath := networkPath + "/member/" + node
	var nw ztNetwork
	if err := api.zt("GET", networkPath, nil, &nw); err != nil {
		return err
	}
	var member ztMember
	err := api.zt("GET", memberPath, nil, &member)
	if create {
		if err == nil {
			return &httpError{409, "Member already exists"}
		}
		if !missingZT(err) {
			return err
		}
	} else if err != nil {
		return err
	}
	fields := map[string]any{}
	changedField(fields, "name", p.Name)
	changedField(fields, "activeBridge", p.Bridge)
	if p.Authorized != nil {
		if !nw.Private {
			return &httpError{400, "Authorization is automatic on a public network"}
		}
		fields["authorized"] = *p.Authorized
	}
	if p.AutoIP != nil {
		fields["noAutoAssignIps"] = !*p.AutoIP
	}
	if p.IPs != nil {
		ips := make([]string, 0, len(*p.IPs))
		seen := map[netip.Addr]bool{}
		for _, ip := range *p.IPs {
			addr, ok := plainIP(ip)
			if !ok || seen[addr] {
				return &httpError{400, "Invalid or duplicate member IP: " + ip}
			}
			seen[addr] = true
			ips = append(ips, addr.String())
		}
		fields["ipAssignments"] = mergeEdits(member.IPAssignments, p.Base.IPs, ips)
	}
	if err := api.zt("POST", memberPath, fields, nil); err != nil {
		return err
	}
	status := 200
	if create {
		status = 201
	}
	writeNetworkResult(w, status, node, "", nil)
	return nil
}
