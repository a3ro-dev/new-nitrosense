package core

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/a3ro-dev/new-nitrosense/internal/ades"
	"github.com/a3ro-dev/new-nitrosense/internal/curve"
)

// pts builds a curve from temp, pct pairs (vet rejects unkeyed literals of another package's struct).
func pts(v ...float64) []curve.Point {
	var out []curve.Point
	for i := 0; i+1 < len(v); i += 2 {
		out = append(out, curve.Point{Temp: v[i], Pct: v[i+1]})
	}
	return out
}

func TestSetFanCurveAppliesToRunningController(t *testing.T) {
	be := &fakeBE{r: reading{GPUTemp: 55, HaveUsage: true}}
	s := newTest(be)
	if err := s.SetFanMode(FanCurve, 0, 0); err != nil {
		t.Fatal(err)
	}
	if c, _ := be.last(); c.cpu != 35 { // default curve: 55°C -> 35%
		t.Fatalf("default curve wrote %d%%", c.cpu)
	}
	if err := s.SetFanCurve(pts(40, 50, 60, 60, 85, 100)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { c, _ := be.last(); return c.cpu == 58 }) // 55°C is 3/4 of the way from 50 to 60... 57.5 rounds to 58
	got, _ := s.FanCurve()
	if len(got) != 3 || got[0].Temp != 40 || got[0].Pct != 50 {
		t.Errorf("FanCurve = %v", got)
	}
	s.Close()
}

func TestSetFanCurveRejectsUnsafeCurves(t *testing.T) {
	s := newTest(&fakeBE{})
	if err := s.SetFanCurve(pts(40, 0, 85, 30)); err == nil {
		t.Error("a curve that tops out at 30% was accepted")
	}
	if got, _ := s.FanCurve(); len(got) != len(curve.Default) {
		t.Errorf("rejected curve replaced the old one: %v", got)
	}
}

// adesStub answers GET_UPDATED_DATA toggles and records SET_DEVICE_DATA calls.
type adesStub struct {
	mu     sync.Mutex
	status map[string]int // functions that exist, with their value
	sets   []string
}

func (a *adesStub) serve(t *testing.T) *ades.Client {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				hdr := make([]byte, 8)
				if _, err := io.ReadFull(conn, hdr); err != nil {
					return
				}
				var req struct {
					Function  string
					Parameter struct{ Status int }
				}
				json.NewDecoder(conn).Decode(&req)
				id := binary.LittleEndian.Uint32(hdr[4:])
				a.mu.Lock()
				defer a.mu.Unlock()
				v, ok := a.status[req.Function]
				switch {
				case req.Function == "VERSION":
					io.WriteString(conn, `{"data":"1.2","request":"VERSION","result":"0"}`)
				case req.Function == "SUPPORT_LCD_OVERDRIVE":
					io.WriteString(conn, `{"data":[0],"request":"SUPPORT_LCD_OVERDRIVE","result":"0"}`)
				case id == ades.PacketSetDeviceData && ok:
					a.status[req.Function] = req.Parameter.Status
					a.sets = append(a.sets, req.Function)
					io.WriteString(conn, `{"request":"x","result":"0"}`)
				case id == ades.PacketUpdatedData && ok:
					b, _ := json.Marshal(map[string]any{"data": map[string]int{"status": v}, "request": req.Function, "result": "0"})
					conn.Write(b)
				default:
					io.WriteString(conn, `{"request":"x","result":"3"}`)
				}
			}()
		}
	}()
	return &ades.Client{Addr: ln.Addr().String(), Timeout: 2 * time.Second}
}

func TestTogglesListOnlyWhatTheModelAnswers(t *testing.T) {
	// ANV15-51: three keyboard toggles answer, LCD_OVERDRIVE answers but reports no support, BOOT_SOUND errors.
	stub := &adesStub{status: map[string]int{"BACKLIGHT_30S": 1, "WIN_KEY": 1, "STICKY_KEY": 0, "LCD_OVERDRIVE": 0}}
	s := newService(&fakeBE{}, stub.serve(t))
	got, err := s.Toggles()
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, g := range got {
		ids = append(ids, g.ID)
	}
	if len(got) != 3 || ids[0] != "backlight_30s" || ids[1] != "win_key" || ids[2] != "sticky_key" || !got[0].On || got[2].On {
		t.Fatalf("got %v", got)
	}
	if err := s.SetToggle("sticky_key", true); err != nil {
		t.Fatal(err)
	}
	if on, _ := s.ades.Toggle("STICKY_KEY"); !on || len(stub.sets) != 1 {
		t.Errorf("sticky key not written: %v", stub.sets)
	}
	if err := s.SetToggle("boot_sound", true); err == nil {
		t.Error("an unsupported toggle was written")
	}
	if err := s.SetToggle("nonsense", true); err == nil {
		t.Error("an unknown toggle was accepted")
	}
	if len(stub.sets) != 1 {
		t.Errorf("unexpected writes: %v", stub.sets)
	}
}

func TestParseBattery(t *testing.T) {
	// captured from the ANV15-51 on AC at full charge, then a made-up discharge sample
	b, err := parseBattery(`{"remaining":35820,"charge":0,"discharge":0,"voltage":17298,"online":true,"charging":false,"full":35820,"cycles":718,"pct":100}`, 57800)
	if err != nil {
		t.Fatal(err)
	}
	if !b.Present || b.Percent != 100 || !b.ACOnline || b.RateW != 0 || b.MinutesLeft != -1 || b.Cycles != 718 {
		t.Errorf("full on AC: %+v", b)
	}
	if b.HealthPct < 61.9 || b.HealthPct > 62.1 || b.DesignWh != 57.8 {
		t.Errorf("health %.1f design %.1f", b.HealthPct, b.DesignWh)
	}
	b, _ = parseBattery(`{"remaining":17910,"charge":0,"discharge":25000,"voltage":15600,"online":false,"charging":false,"full":35820,"cycles":718,"pct":50}`, 0)
	if b.RateW != -25 || b.Percent != 50 || b.MinutesLeft != 42 || b.HealthPct != 0 {
		t.Errorf("discharging: %+v", b)
	}
	b, _ = parseBattery(`{"remaining":17910,"charge":40000,"discharge":0,"online":true,"charging":true,"full":35820,"pct":50}`, 0)
	if b.RateW != 40 || b.MinutesLeft != 26 {
		t.Errorf("charging: %+v", b)
	}
	if b, _ := parseBattery(`{"remaining":null,"full":null,"pct":null}`, 0); b.Present {
		t.Error("no battery reported as present")
	}
	if _, err := parseBattery("not json", 0); err == nil {
		t.Error("garbage accepted")
	}
}
