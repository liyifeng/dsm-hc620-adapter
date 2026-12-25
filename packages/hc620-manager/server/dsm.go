package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DSM requests stay on loopback. Redirects are refused to keep credentials local.
var dsmClient = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

const dsmBase = "http://127.0.0.1:5000/webapi/"

type dsmResponse struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   json.RawMessage `json:"error"`
}

func dsmCall(api, method string, version int, sid string, extra url.Values) (json.RawMessage, error) {
	return dsmCallWithToken(api, method, version, sid, extra, "")
}
func dsmCallWithToken(api, method string, version int, sid string, extra url.Values, token string) (json.RawMessage, error) {
	params := url.Values{"api": {"SYNO.API.Info"}, "version": {"1"}, "method": {"query"}, "query": {api}}
	resp, err := dsmClient.PostForm(dsmBase+"entry.cgi", params)
	if err != nil {
		return nil, fmt.Errorf("DSM API unavailable")
	}
	var info dsmResponse
	err = json.NewDecoder(io.LimitReader(resp.Body, 1024*1024)).Decode(&info)
	resp.Body.Close()
	if err != nil || !info.Success {
		return nil, fmt.Errorf("DSM API discovery failed")
	}
	var paths map[string]struct {
		Path string `json:"path"`
	}
	if json.Unmarshal(info.Data, &paths) != nil {
		return nil, fmt.Errorf("invalid DSM API discovery")
	}
	p, ok := paths[api]
	if !ok || !regexp.MustCompile(`^[A-Za-z0-9_.-]+\.cgi$`).MatchString(p.Path) || filepath.Base(p.Path) != p.Path {
		return nil, fmt.Errorf("DSM API unavailable: %s", api)
	}
	if extra == nil {
		extra = url.Values{}
	}
	extra.Set("api", api)
	extra.Set("method", method)
	extra.Set("version", fmt.Sprint(version))
	if sid != "" {
		extra.Set("_sid", sid)
	}
	req, err := http.NewRequest(http.MethodPost, dsmBase+p.Path, strings.NewReader(extra.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if token != "" && sid != "" {
		req.Header.Set("X-SYNO-TOKEN", token)
	}
	resp, err = dsmClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("DSM request failed")
	}
	defer resp.Body.Close()
	var result dsmResponse
	if json.NewDecoder(io.LimitReader(resp.Body, 16*1024*1024)).Decode(&result) != nil || !result.Success {
		if challenge := loginChallenge(api, method, result.Error); challenge != nil {
			return nil, challenge
		}
		return nil, fmt.Errorf("DSM rejected %s.%s", api, method)
	}
	return result.Data, nil
}
func loginDSM(user, password, otp string) (string, error) {
	if !validUser.MatchString(user) || password == "" {
		return "", fmt.Errorf("invalid login")
	}
	values := url.Values{"account": {user}, "passwd": {password}, "session": {"HC620Manager"}, "format": {"sid"}}
	if otp != "" {
		values.Set("otp_code", otp)
	}
	data, err := dsmCall("SYNO.API.Auth", "login", 6, "", values)
	if err != nil {
		return "", err
	}
	var session struct {
		SID string `json:"sid"`
	}
	if json.Unmarshal(data, &session) != nil || session.SID == "" {
		return "", fmt.Errorf("DSM did not issue a session")
	}
	if !localAdmin(user) {
		logoutDSM(session.SID)
		return "", fmt.Errorf("local administrator required")
	}
	return session.SID, nil
}

func localAdmin(user string) bool {
	if !validUser.MatchString(user) {
		return false
	}
	groups, err := command("id", "-Gn", user)
	admin := false
	for _, group := range strings.Fields(groups) {
		if group == "administrators" {
			admin = true
		}
	}
	return err == nil && admin
}
func logoutDSM(sid string) {
	_, _ = dsmCall("SYNO.API.Auth", "logout", 6, sid, url.Values{"session": {"HC620Manager"}})
}

var diskIDPattern = regexp.MustCompile(`^(sata|sas|sd|nvme|hc620_)[a-zA-Z0-9_]+$`)

func jsonArray(raw json.RawMessage) bool {
	var values []json.RawMessage
	return json.Unmarshal(raw, &values) == nil && values != nil
}

type diskInfo struct {
	WWID   string
	Serial string
	ID     string
	Slot   int
	Bytes  uint64
}

func diskMetadata(id string, record map[string]json.RawMessage) diskInfo {
	slot, _ := strconv.Atoi(strings.Trim(string(record["slot_id"]), `"`))
	if slot < 0 {
		slot = 0
	}
	size, _ := strconv.ParseUint(strings.Trim(string(record["size_total"]), `"`), 10, 64)
	var serial string
	_ = json.Unmarshal(record["serial"], &serial)
	return diskInfo{Serial: strings.TrimSpace(serial), ID: id, Slot: slot, Bytes: size}
}

func unusedRecord(record map[string]json.RawMessage) bool {
	used := record["used_by"]
	var owner, status string
	if len(used) == 0 || string(used) == "null" || json.Unmarshal(used, &owner) != nil || owner != "" {
		return false
	}
	if json.Unmarshal(record["status"], &status) != nil {
		return false
	}
	return status == "normal" || status == "initialized" || status == "not_initialized"
}

func collectDiskIDs(raw json.RawMessage, blocked map[string]bool) {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return
	}
	var visit func(any)
	visit = func(v any) {
		switch x := v.(type) {
		case string:
			if diskIDPattern.MatchString(x) {
				blocked[x] = true
			}
		case []any:
			for _, item := range x {
				visit(item)
			}
		case map[string]any:
			for _, item := range x {
				visit(item)
			}
		}
	}
	visit(value)
}

// DSM-listed disks require explicit unused status. A TYPE_ZBC device without
// a standard block node can be absent from DSM entirely (see addZonedDisks).
// Resolve DSM disk IDs through sysfs to the SCSI address used by inventory.
func dsmAllowed(sid string) (map[string]diskInfo, error) {
	return inventoryWithToken(sid, "")
}
func inventoryWithToken(sid, token string) (map[string]diskInfo, error) {
	if sid == "" {
		return nil, fmt.Errorf("DSM session required")
	}
	data, err := dsmCallWithToken("SYNO.Storage.CGI.Storage", "load_info", 1, sid, nil, token)
	var records []map[string]json.RawMessage
	blocked := map[string]bool{}
	var snapshot []byte
	if err == nil {
		var doc map[string]json.RawMessage
		if json.Unmarshal(data, &doc) != nil || json.Unmarshal(doc["disks"], &records) != nil || !jsonArray(doc["disks"]) ||
			!jsonArray(doc["storagePools"]) {
			return nil, fmt.Errorf("unrecognized DSM disk inventory")
		}
		snapshot = data
		for _, key := range []string{"storagePools", "detected_pools", "missing_pools", "sharedCaches", "ssdCaches"} {
			collectDiskIDs(doc[key], blocked)
		}
	} else {
		data, err = dsmCallWithToken("SYNO.Core.Storage.Disk", "list", 1, sid, nil, token)
		if err != nil {
			return nil, fmt.Errorf("DSM storage inventory unavailable")
		}
		var doc map[string]json.RawMessage
		if json.Unmarshal(data, &doc) != nil || json.Unmarshal(doc["disks"], &records) != nil || !jsonArray(doc["disks"]) {
			return nil, fmt.Errorf("unrecognized DSM disk inventory")
		}
		pool, e := dsmCallWithToken("SYNO.Core.Storage.Pool", "list", 1, sid, nil, token)
		if e != nil {
			return nil, fmt.Errorf("DSM pool inventory unavailable")
		}
		var pools map[string]json.RawMessage
		if json.Unmarshal(pool, &pools) != nil || !jsonArray(pools["storagePools"]) {
			return nil, fmt.Errorf("unrecognized DSM pool inventory")
		}
		collectDiskIDs(pools["storagePools"], blocked)
	}
	spare, e := dsmCallWithToken("SYNO.Storage.CGI.Spare", "list", 1, sid, nil, token)
	if e != nil {
		return nil, fmt.Errorf("DSM spare inventory unavailable")
	}
	var spares map[string]json.RawMessage
	if json.Unmarshal(spare, &spares) != nil || !jsonArray(spares["hotSpares"]) {
		return nil, fmt.Errorf("unrecognized DSM spare inventory")
	}
	collectDiskIDs(spares["hotSpares"], blocked)
	allowed := map[string]diskInfo{}
	counts := map[string]int{}
	for _, record := range records {
		var id string
		if json.Unmarshal(record["id"], &id) == nil {
			counts[id]++
		}
	}
	ambiguous := map[string]bool{}
	add := func(address string, info diskInfo) {
		if _, exists := allowed[address]; exists || ambiguous[address] {
			delete(allowed, address)
			ambiguous[address] = true
			return
		}
		allowed[address] = info
	}
	for _, record := range records {
		var id string
		if json.Unmarshal(record["id"], &id) != nil || !diskIDPattern.MatchString(id) || blocked[id] || counts[id] != 1 {
			continue
		}
		// An explicit unused status plus no pool ownership is required.
		if !unusedRecord(record) {
			continue
		}
		path, err := filepath.EvalSymlinks("/sys/class/block/" + id + "/device")
		if err == nil {
			address := filepath.Base(path)
			if regexp.MustCompile(`^[0-9]+:[0-9]+:[0-9]+:[0-9]+$`).MatchString(address) {
				add(address, diskMetadata(id, record))
				continue
			}
		}
		// TYPE_ZBC devices can lack a block node until the HC620 driver binds.
		var serial string
		if json.Unmarshal(record["serial"], &serial) != nil || strings.TrimSpace(serial) == "" {
			continue
		}
		matches := []string{}
		for _, dev := range entries("/sys/class/scsi_device") {
			base := filepath.Join("/sys/class/scsi_device", dev.Name(), "device")
			value := scsiSerial(base)
			if value == strings.TrimSpace(serial) {
				matches = append(matches, dev.Name())
			}
		}
		if len(matches) == 1 {
			add(matches[0], diskMetadata(id, record))
		}
	}
	if len(snapshot) > 0 {
		addZonedDisks(allowed, records, blocked, append(append(snapshot, '\n'), spare...))
	}
	return allowed, nil
}

func scsiSerial(base string) string {
	if serial := read(filepath.Join(base, "serial")); serial != "" {
		return serial
	}
	b, err := os.ReadFile(filepath.Join(base, "vpd_pg80"))
	if err != nil || len(b) < 5 || b[1] != 0x80 || int(b[2])*256+int(b[3]) != len(b)-4 {
		return ""
	}
	return strings.TrimSpace(string(b[4:]))
}

// Never infer availability from a missing DSM row alone. Require a complete
// inventory of known block devices, plus the existing WWID and topology checks.
func addZonedDisks(allowed map[string]diskInfo, records []map[string]json.RawMessage, blocked map[string]bool, snapshot []byte) {
	known := map[string]bool{}
	seen := map[string]bool{}
	for _, record := range records {
		var id string
		if json.Unmarshal(record["id"], &id) != nil || !diskIDPattern.MatchString(id) || seen[id] {
			return
		}
		seen[id] = true
		path, err := filepath.EvalSymlinks("/sys/class/block/" + id + "/device")
		if err != nil {
			return
		}
		known[filepath.Base(path)] = true
	}
	for id := range blocked {
		if !seen[id] {
			return
		}
	}
	cfg, err := configs()
	if err != nil && !os.IsPermission(err) {
		return
	}
	// An unprivileged preview cannot accept holders without a matching map.
	ds, err := inventory(cfg)
	if err != nil {
		return
	}

	for _, d := range ds {
		if known[d.Address] {
			continue
		}
		base := filepath.Join("/sys/class/scsi_device", d.Address, "device")
		serial := scsiSerial(base)
		if !zonedIdentityAbsent(serial, d.WWID, string(snapshot)) || !dedicatedZonedDevice(base) {
			continue
		}
		allowed[d.Address] = diskInfo{WWID: d.WWID, Serial: serial, Bytes: d.Bytes}
	}
}

func zonedIdentityAbsent(serial, id, snapshot string) bool {
	if !validID.MatchString(serial) || len(serial) < 4 || !strings.HasPrefix(id, "naa.") || len(id) != 20 {
		return false
	}
	if _, err := strconv.ParseUint(id[4:], 16, 64); err != nil {
		return false
	}
	snapshot = strings.ToLower(snapshot)
	return !strings.Contains(snapshot, strings.ToLower(serial)) && !strings.Contains(snapshot, strings.ToLower(id[4:])) && !strings.Contains(snapshot, "hsh721414ale6m4")
}

func dedicatedZonedDevice(base string) bool {
	driver, err := os.Readlink(filepath.Join(base, "driver"))
	blocks, blockErr := os.ReadDir(filepath.Join(base, "block"))
	if os.IsNotExist(err) && os.IsNotExist(blockErr) {
		return true
	}
	return err == nil && filepath.Base(driver) == "hc620_sd" && blockErr == nil && len(blocks) == 1 && strings.HasPrefix(blocks[0].Name(), "hc620_")
}
