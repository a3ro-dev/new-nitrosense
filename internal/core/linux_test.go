//go:build linux

package core

import "testing"

func TestPctToPWMExactRoundTrip(t *testing.T) {
	for pct := 0; pct <= 100; pct++ {
		pwm := pctToPWM(pct)
		if pwm < 0 || pwm > 255 {
			t.Fatalf("pctToPWM(%d) = %d out of 0..255", pct, pwm)
		}
		// Match acer_wmi_hwmon_write's integer conversion: (pwm * 100) / 255.
		if got := (pwm * 100) / 255; got != pct {
			t.Fatalf("pct=%d -> pwm=%d -> acer_wmi pct=%d", pct, pwm, got)
		}
	}
}

func TestParseCPUList(t *testing.T) {
	got := parseCPUList("0-1,4-5,8")
	want := []int{0, 1, 4, 5, 8}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestParseCacheSizeKB(t *testing.T) {
	if got := parseCacheSizeKB("12288K"); got != 12288 {
		t.Fatalf("12288K = %d", got)
	}
	if got := parseCacheSizeKB("12M"); got != 12288 {
		t.Fatalf("12M = %d", got)
	}
}

func TestParseUDisksNVMeSMART(t *testing.T) {
	attrsRaw := `{"type":"a{sv}","data":[{"avail_spare":{"type":"y","data":100},"spare_thresh":{"type":"y","data":10},"percent_used":{"type":"y","data":5},"total_data_read":{"type":"t","data":58436576768000},"total_data_written":{"type":"t","data":39992155136000},"power_cycles":{"type":"t","data":3019},"unsafe_shutdowns":{"type":"t","data":676},"media_errors":{"type":"t","data":0}}]}`
	propsRaw := `{"type":"a{sv}","data":[{"SmartPowerOnHours":{"type":"t","data":5429},"SmartTemperature":{"type":"q","data":303},"SmartCriticalWarning":{"type":"as","data":[]}}]}`
	var h nvmeDriveHealth
	h.Model = "HFS512GEJ9X110N"
	h.LinkSpeed = "8.0 GT/s PCIe"
	h.LinkWidth = "4"

	entry := udisksNVMeEntry{
		Props:       parseDBusVariantMap(propsRaw),
		CtrlPropsOK: true,
		Attrs:       parseDBusVariantMap(attrsRaw),
	}
	if !applyUDisksNVMeSMART(&h, entry) {
		t.Fatal("applyUDisksNVMeSMART returned false")
	}
	if nvmeHealthPct(h) != 95 || h.PercentUsed != 5 || h.AvailSpare != 100 || !h.CtrlPropsOK {
		t.Fatalf("unexpected wear/spare: %+v", h)
	}
	if h.TempC != 30 || h.PowerOnHours != 5429 || h.BytesWritten != 39992155136000 {
		t.Fatalf("unexpected smart metrics: %+v", h)
	}
	detail := formatNVMePortDetail(h)
	want := "NVMe 8.0 GT/s x4 · 95% health (40.0 TBW) · 30°C"
	if detail != want {
		t.Fatalf("detail = %q, want %q", detail, want)
	}

	var partial nvmeDriveHealth
	if applyUDisksNVMeSMART(&partial, udisksNVMeEntry{Attrs: parseDBusVariantMap(attrsRaw)}) {
		t.Fatal("expected incomplete result when CtrlPropsOK is false")
	}
	if !partial.HasSMART || partial.CtrlPropsOK || partial.PercentUsed != 5 {
		t.Fatalf("unexpected partial metrics: %+v", partial)
	}
}

func TestParseNVMeCLISmartJSON(t *testing.T) {
	rawScalar := `{"critical_warning":0,"temperature":304,"avail_spare":99,"spare_thresh":10,"percent_used":8,"data_units_read":1000000,"data_units_written":2000000,"power_cycles":50,"power_on_hours":400,"unsafe_shutdowns":3,"media_errors":1}`
	var h nvmeDriveHealth
	if !parseNVMeCLISmartJSON(rawScalar, &h) {
		t.Fatal("parseNVMeCLISmartJSON scalar failed")
	}
	if nvmeHealthPct(h) != 92 || h.TempC != 31 || h.BytesWritten != 1024000000000 || h.MediaErrors != 1 || len(h.CriticalWarn) != 0 {
		t.Fatalf("unexpected CLI parsed metrics: %+v", h)
	}

	rawObj := `{"critical_warning":{"value":2,"available_spare":0,"temp_threshold":1},"temperature":305,"avail_spare":98,"spare_thresh":10,"percent_used":12,"data_units_read":10,"data_units_written":20,"power_cycles":5,"power_on_hours":10,"unsafe_shutdowns":0,"media_errors":0}`
	var h2 nvmeDriveHealth
	if !parseNVMeCLISmartJSON(rawObj, &h2) {
		t.Fatal("parseNVMeCLISmartJSON object failed")
	}
	if len(h2.CriticalWarn) != 1 || h2.CriticalWarn[0] != "0x2" || h2.TempC != 32 || !h2.CtrlPropsOK {
		t.Fatalf("unexpected v2.11 object parsed metrics: %+v", h2)
	}
}
