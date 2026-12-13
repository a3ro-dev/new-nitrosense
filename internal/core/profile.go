package core

import (
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/a3ro-dev/new-nitrosense/internal/ades"
)

// A profile is what one performance mode sets. Acer's OPERATING_MODE alone moves the EC's power limits
// (performance lifts the dGPU to 75 W, balanced and quiet hold it near 60 W) but leaves Windows on whatever
// power mode it had, so the CPU keeps boosting the same. Each profile also sets the Windows power side.
type profile struct {
	name    string
	acer    int    // OPERATING_MODE value
	overlay string // Windows power mode (overlay on the Balanced plan); "" when the plan is not Balanced
	plan    string // "balanced" or "ultimate"
	gpuMHz  int    // dGPU clock ceiling, 0 for none (needs admin)
}

const (
	overlayEfficiency  = "{961CC777-2547-4F9D-8174-7D86181B8A7A}" // Best power efficiency
	overlayBalanced    = "{00000000-0000-0000-0000-000000000000}"
	overlayPerformance = "{DED574B5-45A0-4F42-8737-46345C09C238}" // Best performance
	planBalanced       = "{381B4222-F694-41F0-9685-FF5BB260DF2E}"
	planUltimateBase   = "{E9A42B02-D5DF-448D-AA00-03F14749EB61}" // the hidden template Ultimate Performance copies
)

// profiles in the order the UI shows them, calm to hot. Whisper is NVIDIA's old idea (the dGPU held back so
// the fans stay quiet) on top of Acer's quiet mode; ultimate is performance on Windows' Ultimate Performance plan.
var profiles = []profile{
	{name: "whisper", acer: ades.OpQuiet, overlay: overlayEfficiency, plan: "balanced", gpuMHz: 1200},
	{name: "eco", acer: ades.OpEco, overlay: overlayEfficiency, plan: "balanced"},
	{name: "quiet", acer: ades.OpQuiet, overlay: overlayEfficiency, plan: "balanced"},
	{name: "balanced", acer: ades.OpDefault, overlay: overlayBalanced, plan: "balanced"},
	{name: "performance", acer: ades.OpExtreme, overlay: overlayPerformance, plan: "balanced"},
	{name: "turbo", acer: ades.OpTurbo, overlay: overlayPerformance, plan: "balanced"},
	{name: "ultimate", acer: ades.OpExtreme, plan: "ultimate"},
}

func profileByName(n string) (profile, bool) {
	i := slices.IndexFunc(profiles, func(p profile) bool { return p.name == n })
	if i < 0 {
		return profile{}, false
	}
	return profiles[i], true
}

// availableProfiles keeps the profiles whose Acer mode this model accepts.
func availableProfiles(acer []int) []string {
	var out []string
	for _, p := range profiles {
		if slices.Contains(acer, p.acer) {
			out = append(out, p.name)
		}
	}
	return out
}

// profileName is what the snapshot reports: the profile this app last set while Acer's mode still matches it
// (a hotkey or NitroSense may have changed it since), else the plain Acer name, with ultimate read back from
// the active plan so it survives a restart.
func profileName(acer int, last string, ultimateActive bool) string {
	if p, ok := profileByName(last); ok && p.acer == acer {
		return p.name
	}
	if acer == ades.OpExtreme && ultimateActive {
		return "ultimate"
	}
	if n := opNames[acer]; n != "" {
		return n
	}
	return fmt.Sprintf("unknown(%d)", acer)
}

func (s *service) OperatingModes() ([]string, error) {
	vals, err := s.supportedOps()
	if err != nil {
		return nil, err
	}
	out := availableProfiles(vals)
	if s.ades == nil {
		out = slices.DeleteFunc(out, func(n string) bool { return n == "ultimate" })
	}
	return out, nil
}

// SetOperatingMode sets Acer's mode first (the part that moves the EC's limits), then the Windows side.
// A Windows failure is returned after the Acer mode is already in place, so the caller can say what stuck.
func (s *service) SetOperatingMode(mode string) error {
	mode = strings.ToLower(strings.TrimSpace(mode))
	vals, err := s.supportedOps()
	if err != nil {
		return err
	}
	p, ok := profileByName(mode)
	if !ok || !slices.Contains(vals, p.acer) || (s.ades == nil && p.name == "ultimate") {
		avail, _ := s.OperatingModes()
		return fmt.Errorf("operating mode %q is not supported on this model (supported: %s)", mode, strings.Join(avail, ", "))
	}
	if s.ades != nil {
		if err := s.ades.SetOperatingMode(p.acer); err != nil {
			return err
		}
	} else {
		if err := setLinuxOperatingMode(p.acer); err != nil {
			return err
		}
	}
	prev, _ := s.profile.Load().(string)
	s.profile.Store(p.name)
	var errs []string
	if err := applyOSPower(p); err != nil {
		errs = append(errs, err.Error())
	}
	if err := s.applyGPUCap(prev, p); err != nil {
		errs = append(errs, err.Error())
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s is on, but %s", p.name, strings.Join(errs, "; "))
	}
	return nil
}

// applyGPUCap holds the dGPU's clocks for whisper and lets them go when leaving it. nvidia-smi needs admin
// for both; without it whisper still gets Acer's quiet mode and the efficiency power mode.
func (s *service) applyGPUCap(prev string, p profile) error {
	was, _ := profileByName(prev)
	if p.gpuMHz == 0 && was.gpuMHz == 0 {
		return nil
	}
	if !isAdmin() {
		if p.gpuMHz > 0 {
			return fmt.Errorf("the dGPU clock cap needs the app running as administrator")
		}
		return nil
	}
	if p.gpuMHz > 0 {
		return s.LockGPUClocks(210, p.gpuMHz)
	}
	if err := s.ResetGPUClocks(); err != nil {
		log.Println("reset GPU clocks:", err)
	}
	return nil
}
