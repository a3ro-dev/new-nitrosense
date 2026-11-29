// Package ades talks to Acer's AcerAgentService over its local TCP protocol,
// the same channel the NitroSense Electron UI uses (see docs/reverse-engineering.md).
package ades

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"time"
)

const DefaultAddr = "127.0.0.1:46933"

// Packet IDs from NitroSense's PSSdkAdapter.
const (
	PacketInit          uint32 = 0
	PacketMonitorData   uint32 = 10
	PacketUpdatedData   uint32 = 20
	PacketSetDeviceData uint32 = 100
)

type FanMode int

const (
	FanAuto   FanMode = 0
	FanMax    FanMode = 1
	FanCustom FanMode = 2
)

type CustomFan struct {
	Auto  int    `json:"fan_custom_auto"`
	Speed int    `json:"fan_custom_speed"` // percent
	Index int    `json:"fan_index"`
	Name  string `json:"fan_name"` // "CPU" or "GPU"
}

type FanControl struct {
	Mode   FanMode     `json:"mode"`
	Custom []CustomFan `json:"custom_fan_data"`
}

type MonitorData struct {
	CPUTemp    float64 `json:"CPU_TEMPERATURE"`
	CPUUsage   float64 `json:"CPU_USAGE"`
	CPUFreq    float64 `json:"CPU_FREQUENCY"`
	CPUFanRPM  int     `json:"CPU_FANSPEED"`
	GPUTemp    float64 `json:"GPU1_TEMPERATURE"`
	GPUUsage   float64 `json:"GPU1_USAGE"`
	GPUFreq    float64 `json:"GPU1_FREQUENCY"`
	GPUFanRPM  int     `json:"GPU1_FANSPEED"`
	SysTemp    float64 `json:"SYS1_TEMPERATURE"`
	SysFanRPM  int     `json:"SYS1_FANSPEED"`
	RAMUsage   float64 `json:"RAM_USAGE"`
	RAMTotalMB float64 `json:"RAM_TOTAL"`
}

type response struct {
	Data    json.RawMessage `json:"data"`
	Request string          `json:"request"`
	Result  string          `json:"result"`
}

type Client struct {
	Addr    string
	Timeout time.Duration
}

func New() *Client { return &Client{Addr: DefaultAddr, Timeout: 3 * time.Second} }

// Call sends one "ACER" + u32le(id) + JSON packet and decodes the single JSON reply's data into out.
func (c *Client) Call(id uint32, req, out any) error {
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	conn, err := net.DialTimeout("tcp", c.Addr, c.Timeout)
	if err != nil {
		return fmt.Errorf("acer service not reachable at %s: %w", c.Addr, err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(c.Timeout))

	var pkt bytes.Buffer
	pkt.WriteString("ACER")
	binary.Write(&pkt, binary.LittleEndian, id)
	pkt.Write(body)
	if _, err := conn.Write(pkt.Bytes()); err != nil {
		return err
	}
	var r response
	if err := json.NewDecoder(conn).Decode(&r); err != nil {
		return fmt.Errorf("bad reply: %w", err)
	}
	if r.Result != "0" {
		return fmt.Errorf("%s failed: result=%s", r.Request, r.Result)
	}
	if out != nil && len(r.Data) > 0 {
		return json.Unmarshal(r.Data, out)
	}
	return nil
}

func (c *Client) Version() (v string, err error) {
	err = c.Call(PacketInit, map[string]string{"Function": "VERSION"}, &v)
	return
}

func (c *Client) Monitor() (m MonitorData, err error) {
	err = c.Call(PacketMonitorData, struct{}{}, &m)
	return
}

func (c *Client) FanControl() (f FanControl, err error) {
	err = c.Call(PacketUpdatedData, map[string]string{"Function": "FAN_CONTROL"}, &f)
	return
}

func (c *Client) SetFanControl(f FanControl) error {
	return c.Call(PacketSetDeviceData, map[string]any{"Function": "FAN_CONTROL", "Parameter": f}, nil)
}

// SetFans switches mode; cpu/gpu percent only matter for FanCustom.
func (c *Client) SetFans(mode FanMode, cpu, gpu int) error {
	return c.SetFanControl(FanControl{Mode: mode, Custom: []CustomFan{
		{Speed: cpu, Name: "CPU"},
		{Speed: gpu, Name: "GPU"},
	}})
}
