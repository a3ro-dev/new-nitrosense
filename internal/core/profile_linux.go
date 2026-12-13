//go:build linux

package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/a3ro-dev/new-nitrosense/internal/ades"
)

const (
	platformProfilePath        = "/sys/firmware/acpi/platform_profile"
	platformProfileChoicesPath = "/sys/firmware/acpi/platform_profile_choices"
)

func linuxPlatformChoices() ([]string, error) {
	b, err := os.ReadFile(platformProfileChoicesPath)
	if err != nil {
		return nil, fmt.Errorf("platform_profile not exposed (load acer_wmi with predator_v4=1): %w", err)
	}
	return strings.Fields(string(b)), nil
}

func isANV1551() bool {
	b, err := os.ReadFile("/sys/class/dmi/id/product_name")
	return err == nil && strings.TrimSpace(string(b)) == "Nitro ANV15-51"
}

func linuxSupportedOps() ([]int, error) {
	choices, err := linuxPlatformChoices()
	if err != nil {
		return nil, err
	}
	hasBalPerf := slices.Contains(choices, "balanced-performance")
	anv1551 := isANV1551()
	var ops []int
	for _, c := range choices {
		switch c {
		case "low-power":
			ops = append(ops, ades.OpEco)
		case "quiet":
			ops = append(ops, ades.OpQuiet)
		case "balanced":
			ops = append(ops, ades.OpDefault)
		case "balanced-performance":
			ops = append(ops, ades.OpExtreme)
		case "performance":
			if !hasBalPerf {
				ops = append(ops, ades.OpExtreme)
			} else if !anv1551 {
				// acer_wmi maps "performance" to WMI 0x5 (Turbo), which SSDT10 Case(0x16) on ANV15-51 does not support.
				ops = append(ops, ades.OpTurbo)
			}
		}
	}
	if len(ops) == 0 {
		return nil, errors.New("no supported ACPI platform_profile choices found")
	}
	return ops, nil
}

func currentLinuxProfile() (string, error) {
	b, err := os.ReadFile(platformProfilePath)
	if err != nil {
		return "", err
	}
	cur := strings.TrimSpace(string(b))
	switch cur {
	case "low-power":
		return "eco", nil
	case "quiet":
		return "quiet", nil
	case "balanced":
		return "balanced", nil
	case "balanced-performance":
		return "performance", nil
	case "performance":
		if choices, err := linuxPlatformChoices(); err == nil && slices.Contains(choices, "balanced-performance") {
			return "turbo", nil
		}
		return "performance", nil
	default:
		return cur, nil
	}
}

func setLinuxOperatingMode(acer int) error {
	choices, err := linuxPlatformChoices()
	if err != nil {
		return err
	}
	hasBalPerf := slices.Contains(choices, "balanced-performance")
	var target string
	switch acer {
	case ades.OpEco:
		target = "low-power"
	case ades.OpQuiet:
		target = "quiet"
	case ades.OpDefault:
		target = "balanced"
	case ades.OpExtreme:
		if hasBalPerf {
			target = "balanced-performance"
		} else {
			target = "performance"
		}
	case ades.OpTurbo:
		target = "performance"
	default:
		return fmt.Errorf("unsupported Acer operating mode %d", acer)
	}
	if !slices.Contains(choices, target) {
		return fmt.Errorf("platform_profile %q not supported (choices: %s)", target, strings.Join(choices, ", "))
	}
	return writeSysfs(platformProfilePath, target)
}

// applyOSPower syncs intel_pstate energy_performance_preference when writable.
func applyOSPower(p profile) error {
	var epp string
	switch p.name {
	case "whisper", "eco", "quiet":
		epp = "power"
	case "balanced":
		epp = "balance_performance"
	case "performance", "turbo", "ultimate":
		epp = "performance"
	default:
		return nil
	}
	policies, _ := filepath.Glob("/sys/devices/system/cpu/cpufreq/policy*/energy_performance_preference")
	for _, path := range policies {
		_ = os.WriteFile(path, []byte(epp+"\n"), 0o644) // optional; platform_profile already moves EC limits
	}
	return nil
}
