package ades

// Operating modes, from NitroSense's OPERATING_MODE enum. Which of them a model
// accepts comes from SupportedOperatingModes (the ANV15-51 reports 0, 1, 4, 6).
const (
	OpQuiet   = 0
	OpDefault = 1 // "balanced"
	OpExtreme = 4 // "performance"
	OpTurbo   = 5
	OpEco     = 6 // battery power
)

// list decodes the {"data":[...]} replies of the SUPPORT_* queries.
func (c *Client) list(fn string) (v []int, err error) {
	err = c.Call(PacketInit, map[string]string{"Function": fn}, &v)
	return
}

// SupportedOperatingModes returns the OPERATING_MODE values this model accepts.
func (c *Client) SupportedOperatingModes() ([]int, error) {
	return c.list("SUPPORT_OPERATING_MODE_CAPABILITY")
}

// SupportsGPUMode reports whether the model has a switchable GPU mode (MUX). The ANV15-51 does not.
func (c *Client) SupportsGPUMode() (bool, error) {
	v, err := c.list("SUPPORT_GPU_MODE")
	return len(v) > 0 && v[0] == 1, err
}

func (c *Client) mode(fn string) (m struct {
	Mode int `json:"mode"`
}, err error) {
	err = c.Call(PacketUpdatedData, map[string]string{"Function": fn}, &m)
	return
}

func (c *Client) OperatingMode() (int, error) {
	m, err := c.mode("OPERATING_MODE")
	return m.Mode, err
}

// SetOperatingMode writes OPERATING_MODE; the caller must check it against SupportedOperatingModes.
func (c *Client) SetOperatingMode(mode int) error {
	return c.Call(PacketSetDeviceData, map[string]any{"Function": "OPERATING_MODE", "Parameter": map[string]int{"mode": mode}}, nil)
}

// GPUMode is 0 for hybrid, non-zero for discrete-only (NitroSense's DiscreteGPUonlyEnabled).
func (c *Client) GPUMode() (int, error) {
	m, err := c.mode("GPU_MODE")
	return m.Mode, err
}

// SetGPUMode takes effect after a reboot.
func (c *Client) SetGPUMode(mode int) error {
	return c.Call(PacketSetDeviceData, map[string]any{"Function": "GPU_MODE", "Parameter": map[string]int{"mode": mode}}, nil)
}

// Toggle reads one of the on/off settings (BACKLIGHT_30S, WIN_KEY, STICKY_KEY, LCD_OVERDRIVE, BOOT_SOUND,
// BATTERY_BOOST, ADAPTOR_STATUS). The reply is {"status":0|1}; a model that lacks the setting answers result != 0.
func (c *Client) Toggle(fn string) (on bool, err error) {
	var r struct {
		Status int `json:"status"`
	}
	err = c.Call(PacketUpdatedData, map[string]string{"Function": fn}, &r)
	return r.Status != 0, err
}

// SetToggle writes one of the settings Toggle reads. Request shape from NitroSense's __packReq: {"status":n}.
func (c *Client) SetToggle(fn string, on bool) error {
	n := 0
	if on {
		n = 1
	}
	return c.Call(PacketSetDeviceData, map[string]any{"Function": fn, "Parameter": map[string]int{"status": n}}, nil)
}

// SupportsLCDOverdrive: the ANV15-51 answers [0], and NitroSense hides the switch.
func (c *Client) SupportsLCDOverdrive() (bool, error) {
	v, err := c.list("SUPPORT_LCD_OVERDRIVE")
	return len(v) > 0 && v[0] == 1, err
}
