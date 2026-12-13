//go:build linux

package core

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type nvmeDriveHealth struct {
	Device       string
	Model        string
	Serial       string
	State        string
	LinkSpeed    string
	LinkWidth    string
	TempC        int
	HasSMART     bool
	CtrlPropsOK  bool
	PercentUsed  int
	AvailSpare   int
	SpareThresh  int
	BytesWritten uint64
	BytesRead    uint64
	PowerOnHours uint64
	PowerCycles  uint64
	UnsafeOffs   uint64
	MediaErrors  uint64
	CriticalWarn []string
}

type dbusVariant struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

type dbusVariantMapResp struct {
	Data []map[string]dbusVariant `json:"data"`
}

func parseDBusVariantMap(raw string) map[string]dbusVariant {
	var resp dbusVariantMapResp
	if err := json.Unmarshal([]byte(raw), &resp); err != nil || len(resp.Data) == 0 {
		return nil
	}
	return resp.Data[0]
}

func variantUint(m map[string]dbusVariant, key string) (uint64, bool) {
	v, ok := m[key]
	if !ok {
		return 0, false
	}
	var u uint64
	if err := json.Unmarshal(v.Data, &u); err != nil {
		return 0, false
	}
	return u, true
}

func variantString(m map[string]dbusVariant, key string) string {
	v, ok := m[key]
	if !ok {
		return ""
	}
	var s string
	if err := json.Unmarshal(v.Data, &s); err != nil {
		return ""
	}
	return strings.TrimSpace(s)
}

func variantStringSlice(m map[string]dbusVariant, key string) []string {
	v, ok := m[key]
	if !ok {
		return nil
	}
	var out []string
	if err := json.Unmarshal(v.Data, &out); err != nil {
		return nil
	}
	return out
}

func kelvinToC(k uint64) int {
	if k > 200 && k < 600 {
		return int(k) - 273
	}
	return int(k)
}

type udisksNVMeEntry struct {
	Model       string
	Serial      string
	Props       map[string]dbusVariant
	CtrlPropsOK bool
	Attrs       map[string]dbusVariant
}

func applyUDisksNVMeSMART(h *nvmeDriveHealth, e udisksNVMeEntry) bool {
	if len(e.Attrs) == 0 {
		return false
	}
	if v, ok := variantUint(e.Attrs, "percent_used"); ok {
		h.PercentUsed = int(v)
	}
	if v, ok := variantUint(e.Attrs, "avail_spare"); ok {
		h.AvailSpare = int(v)
	}
	if v, ok := variantUint(e.Attrs, "spare_thresh"); ok {
		h.SpareThresh = int(v)
	}
	if v, ok := variantUint(e.Attrs, "total_data_written"); ok {
		h.BytesWritten = v
	}
	if v, ok := variantUint(e.Attrs, "total_data_read"); ok {
		h.BytesRead = v
	}
	if v, ok := variantUint(e.Attrs, "power_cycles"); ok {
		h.PowerCycles = v
	}
	if v, ok := variantUint(e.Attrs, "unsafe_shutdowns"); ok {
		h.UnsafeOffs = v
	}
	if v, ok := variantUint(e.Attrs, "media_errors"); ok {
		h.MediaErrors = v
	}
	if e.CtrlPropsOK && len(e.Props) > 0 {
		if v, ok := variantUint(e.Props, "SmartPowerOnHours"); ok {
			h.PowerOnHours = v
		}
		if v, ok := variantUint(e.Props, "SmartTemperature"); ok && v > 0 {
			h.TempC = kelvinToC(v)
		}
		if warns := variantStringSlice(e.Props, "SmartCriticalWarning"); len(warns) > 0 {
			h.CriticalWarn = warns
		}
		h.CtrlPropsOK = true
	}
	h.HasSMART = true
	return h.CtrlPropsOK
}

// nvmeCriticalWarning decodes both scalar integers (older nvme-cli) and
// object payloads {"value": N, ...} emitted by nvme-cli v2.11+.
type nvmeCriticalWarning int

func (c *nvmeCriticalWarning) UnmarshalJSON(data []byte) error {
	var n int
	if err := json.Unmarshal(data, &n); err == nil {
		*c = nvmeCriticalWarning(n)
		return nil
	}
	var obj struct {
		Value int `json:"value"`
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return err
	}
	*c = nvmeCriticalWarning(obj.Value)
	return nil
}

func parseNVMeCLISmartJSON(raw string, h *nvmeDriveHealth) bool {
	var d struct {
		CriticalWarning  nvmeCriticalWarning `json:"critical_warning"`
		Temperature      int                 `json:"temperature"`
		AvailSpare       int                 `json:"avail_spare"`
		SpareThresh      int                 `json:"spare_thresh"`
		PercentUsed      int                 `json:"percent_used"`
		DataUnitsRead    uint64              `json:"data_units_read"`
		DataUnitsWritten uint64              `json:"data_units_written"`
		PowerCycles      uint64              `json:"power_cycles"`
		PowerOnHours     uint64              `json:"power_on_hours"`
		UnsafeShutdowns  uint64              `json:"unsafe_shutdowns"`
		MediaErrors      uint64              `json:"media_errors"`
	}
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		return false
	}
	h.PercentUsed = d.PercentUsed
	h.AvailSpare = d.AvailSpare
	h.SpareThresh = d.SpareThresh
	h.BytesWritten = d.DataUnitsWritten * 512000
	h.BytesRead = d.DataUnitsRead * 512000
	h.PowerCycles = d.PowerCycles
	h.PowerOnHours = d.PowerOnHours
	h.UnsafeOffs = d.UnsafeShutdowns
	h.MediaErrors = d.MediaErrors
	if d.Temperature > 0 {
		h.TempC = kelvinToC(uint64(d.Temperature))
	}
	if d.CriticalWarning != 0 {
		h.CriticalWarn = []string{fmt.Sprintf("0x%x", int(d.CriticalWarning))}
	} else {
		h.CriticalWarn = nil
	}
	h.CtrlPropsOK = true
	h.HasSMART = true
	return true
}

func readUDisksNVMeEntries() []udisksNVMeEntry {
	if _, err := exec.LookPath("busctl"); err != nil {
		return nil
	}
	tree, err := run(2*time.Second, "busctl", "--no-pager", "tree", "--list", "org.freedesktop.UDisks2")
	if err != nil {
		return nil
	}
	var entries []udisksNVMeEntry
	for _, line := range strings.Split(tree, "\n") {
		p := strings.TrimSpace(line)
		if !strings.HasPrefix(p, "/org/freedesktop/UDisks2/drives/") {
			continue
		}
		attrsOut, err := run(2*time.Second, "busctl", "--no-pager", "--json=short", "call",
			"org.freedesktop.UDisks2", p, "org.freedesktop.UDisks2.NVMe.Controller", "SmartGetAttributes", "a{sv}", "0")
		if err != nil {
			continue
		}
		attrs := parseDBusVariantMap(attrsOut)
		if len(attrs) == 0 {
			continue
		}
		driveOut, _ := run(2*time.Second, "busctl", "--no-pager", "--json=short", "call",
			"org.freedesktop.UDisks2", p, "org.freedesktop.DBus.Properties", "GetAll", "s", "org.freedesktop.UDisks2.Drive")
		ctrlOut, ctrlErr := run(2*time.Second, "busctl", "--no-pager", "--json=short", "call",
			"org.freedesktop.UDisks2", p, "org.freedesktop.DBus.Properties", "GetAll", "s", "org.freedesktop.UDisks2.NVMe.Controller")
		drv := parseDBusVariantMap(driveOut)
		var props map[string]dbusVariant
		if ctrlErr == nil {
			props = parseDBusVariantMap(ctrlOut)
		}
		entries = append(entries, udisksNVMeEntry{
			Model:       variantString(drv, "Model"),
			Serial:      variantString(drv, "Serial"),
			Props:       props,
			CtrlPropsOK: ctrlErr == nil && len(props) > 0,
			Attrs:       attrs,
		})
	}
	return entries
}

func readNVMeHealth() []nvmeDriveHealth {
	devs, _ := filepath.Glob("/sys/class/nvme/nvme[0-9]*")
	sort.Strings(devs)
	if len(devs) == 0 {
		return nil
	}
	udisks := readUDisksNVMeEntries()
	_, hasNVMeCLI := exec.LookPath("nvme")

	out := make([]nvmeDriveHealth, 0, len(devs))
	for _, d := range devs {
		name := filepath.Base(d)
		model := readTrim(filepath.Join(d, "model"))
		if model == "" {
			model = name
		}
		h := nvmeDriveHealth{
			Device:    name,
			Model:     model,
			Serial:    readTrim(filepath.Join(d, "serial")),
			State:     readTrim(filepath.Join(d, "state")),
			LinkSpeed: readTrim(filepath.Join(d, "device", "current_link_speed")),
			LinkWidth: readTrim(filepath.Join(d, "device", "current_link_width")),
		}
		if hwTemps, _ := filepath.Glob(filepath.Join(d, "hwmon*", "temp1_input")); len(hwTemps) > 0 {
			if mc, err := strconv.Atoi(readTrim(hwTemps[0])); err == nil && mc > 0 {
				h.TempC = mc / 1000
			}
		}

		// Match UDisks2 entry by serial first, or single-drive fallback.
		matched := false
		for _, u := range udisks {
			if h.Serial != "" && strings.EqualFold(u.Serial, h.Serial) {
				matched = applyUDisksNVMeSMART(&h, u)
				break
			}
		}
		if !matched && len(devs) == 1 && len(udisks) == 1 {
			matched = applyUDisksNVMeSMART(&h, udisks[0])
		}
		if !matched && hasNVMeCLI == nil {
			if raw, err := run(2*time.Second, "nvme", "smart-log", "-o", "json", "/dev/"+name); err == nil {
				parseNVMeCLISmartJSON(raw, &h)
			}
		}
		out = append(out, h)
	}
	return out
}

func nvmeHealthPct(h nvmeDriveHealth) int {
	pct := 100 - h.PercentUsed
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

func nvmeLinkText(h nvmeDriveHealth) string {
	if h.LinkSpeed == "" {
		return ""
	}
	spd := strings.TrimSpace(strings.TrimSuffix(h.LinkSpeed, "PCIe"))
	if h.LinkWidth != "" {
		return spd + " x" + h.LinkWidth
	}
	return spd
}

func formatNVMePortDetail(h nvmeDriveHealth) string {
	parts := []string{"NVMe"}
	if link := nvmeLinkText(h); link != "" {
		parts[0] = "NVMe " + link
	}
	if h.HasSMART {
		parts = append(parts, fmt.Sprintf("%d%% health (%.1f TBW)", nvmeHealthPct(h), float64(h.BytesWritten)/1e12))
	}
	if h.TempC > 0 {
		parts = append(parts, fmt.Sprintf("%d°C", h.TempC))
	}
	return strings.Join(parts, " · ")
}
