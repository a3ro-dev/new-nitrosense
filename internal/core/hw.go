package core

// Hardware pages: CPU topology and live per-core load, displays, ports and audio. These read Windows directly
// and are the same with any fan backend, so they are package functions rather than Service methods.

// CPUCore is one physical core. Kind is "P" or "E" (from the core's efficiency class); Logical are its threads.
type CPUCore struct {
	Kind    string `json:"kind"`
	Logical []int  `json:"logical"`
}

type CPUCache struct {
	Level  int    `json:"level"`
	Type   string `json:"type"` // data, instruction, unified
	SizeKB int    `json:"size_kb"`
	Ways   int    `json:"ways"`
	Line   int    `json:"line"`
	Shared []int  `json:"shared"` // logical processors sharing this cache
}

type CPUTopology struct {
	Name    string     `json:"name"`
	Cores   []CPUCore  `json:"cores"`
	Caches  []CPUCache `json:"caches"`
	Threads int        `json:"threads"`
}

// CPULive is one sample per logical processor, indexed by logical number.
type CPULive struct {
	Util []float64 `json:"util"` // percent of the time busy, like Task Manager
	MHz  []float64 `json:"mhz"`  // effective clock: nominal frequency times % performance
}

type DisplayMode struct {
	W  int `json:"w"`
	H  int `json:"h"`
	Hz int `json:"hz"`
}

// Display is one active output and the panel on it.
type Display struct {
	Device  string        `json:"device"`  // \\.\DISPLAY1
	Adapter string        `json:"adapter"` // the GPU driving it
	Monitor string        `json:"monitor"`
	Primary bool          `json:"primary"`
	Current DisplayMode   `json:"current"`
	Bits    int           `json:"bits"`
	Modes   []DisplayMode `json:"modes"` // every mode the driver offers, largest first
	MaxHz   int           `json:"max_hz"`
	PosX    int           `json:"pos_x"`
	PosY    int           `json:"pos_y"`
}

// Panel is what the monitor's EDID says, from WMI.
type Panel struct {
	Name       string `json:"name"`
	Maker      string `json:"maker"`
	Product    string `json:"product"`
	Serial     string `json:"serial"`
	Year       int    `json:"year"`
	WidthCm    int    `json:"width_cm"`
	HeightCm   int    `json:"height_cm"`
	Connection string `json:"connection"` // internal, HDMI, DisplayPort...
	Brightness int    `json:"brightness"` // percent, -1 when not controllable
}

// Port is one row on the Ports page: a controller, a connector or something plugged in.
type Port struct {
	ID     string `json:"id,omitempty"` // stable device identifier when Detail carries live telemetry
	Group  string `json:"group"`        // usb, type-c, network, display, bluetooth, storage, problem
	Name   string `json:"name"`
	Status string `json:"status"` // ok, warn, fail, idle
	Detail string `json:"detail"`
}

// AudioStatus is what the Audio page needs from Windows; device tests run in the page itself.
type AudioStatus struct {
	Endpoints []AudioEndpoint `json:"endpoints"`
	DTS       DTSStatus       `json:"dts"`
	VBCable   bool            `json:"vb_cable"`  // a VB-Audio cable exists to route the denoised mic through
	Broadcast string          `json:"broadcast"` // path to NVIDIA Broadcast, "" when not installed
}

type AudioEndpoint struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"` // render or capture
	Status string `json:"status"`
}

// DTSStatus says where DTS:X Ultra stands on this machine and why (see fix-audio.ps1).
type DTSStatus struct {
	AppInstalled bool   `json:"app_installed"`
	AppID        string `json:"app_id"`     // shell:AppsFolder id, to open it
	Components   int    `json:"components"` // DTS software components bound to a device
	Codec        string `json:"codec"`      // the Realtek codec's instance id
	OnDSP        bool   `json:"on_dsp"`     // codec enumerated as INTELAUDIO\..., which the DTS extension targets
	DSPStatus    string `json:"dsp_status"` // Intel SST OED device status
	Active       bool   `json:"active"`
}
