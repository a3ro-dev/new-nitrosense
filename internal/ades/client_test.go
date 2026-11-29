package ades

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"testing"
)

// fakeService accepts one connection, checks framing, and answers like AcerAgentService.
func fakeService(t *testing.T, wantID uint32, reply string) (string, chan map[string]any) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan map[string]any, 1)
	go func() {
		defer ln.Close()
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		hdr := make([]byte, 8)
		if _, err := io.ReadFull(conn, hdr); err != nil {
			return
		}
		if string(hdr[:4]) != "ACER" || binary.LittleEndian.Uint32(hdr[4:]) != wantID {
			t.Errorf("bad header %q", hdr)
		}
		var req map[string]any
		json.NewDecoder(conn).Decode(&req)
		got <- req
		// The real service pretty-prints with tabs and a trailing newline.
		conn.Write([]byte(reply + "\n"))
	}()
	return ln.Addr().String(), got
}

func TestMonitor(t *testing.T) {
	addr, _ := fakeService(t, PacketMonitorData,
		"{\n\t\"data\" : {\"CPU_FANSPEED\" : 4138, \"GPU1_TEMPERATURE\" : 34},\n\t\"request\" : \"GET_MONITOR_DATA\",\n\t\"result\" : \"0\"\n}")
	m, err := (&Client{Addr: addr, Timeout: 2e9}).Monitor()
	if err != nil {
		t.Fatal(err)
	}
	if m.CPUFanRPM != 4138 || m.GPUTemp != 34 {
		t.Fatalf("got %+v", m)
	}
}

func TestSetFansCustom(t *testing.T) {
	addr, got := fakeService(t, PacketSetDeviceData, `{"request":"FAN_CONTROL","result":"0"}`)
	if err := (&Client{Addr: addr, Timeout: 2e9}).SetFans(FanCustom, 40, 55); err != nil {
		t.Fatal(err)
	}
	req := <-got
	p := req["Parameter"].(map[string]any)
	if req["Function"] != "FAN_CONTROL" || p["mode"].(float64) != 2 {
		t.Fatalf("bad request %v", req)
	}
	fans := p["custom_fan_data"].([]any)
	if fans[1].(map[string]any)["fan_custom_speed"].(float64) != 55 {
		t.Fatalf("bad gpu speed %v", fans)
	}
}

func TestErrorResult(t *testing.T) {
	addr, _ := fakeService(t, PacketUpdatedData, `{"request":"FAN_CONTROL","result":"1"}`)
	if _, err := (&Client{Addr: addr, Timeout: 2e9}).FanControl(); err == nil {
		t.Fatal("expected error for non-zero result")
	}
}
