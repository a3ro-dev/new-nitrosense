//go:build windows

package core

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	powrprof            = windows.NewLazySystemDLL("powrprof.dll")
	procSetOverlay      = powrprof.NewProc("PowerSetActiveOverlayScheme")
	procGetActiveScheme = powrprof.NewProc("PowerGetActiveScheme")
	procSetActiveScheme = powrprof.NewProc("PowerSetActiveScheme")
	reSchemeLine        = regexp.MustCompile(`([0-9a-fA-F-]{36})\s+\(([^)]*)\)`)
	ultimateMu          sync.Mutex
	ultimateGUIDs       map[string]bool // every plan named Ultimate Performance (or copied from its template)
	ultimateChecked     time.Time
)

func activeScheme() (string, error) {
	var g *windows.GUID
	if r, _, _ := procGetActiveScheme.Call(0, uintptr(unsafe.Pointer(&g))); r != 0 {
		return "", fmt.Errorf("reading the power plan: error %d", r)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(g)))
	return strings.ToUpper(g.String()), nil
}

func setScheme(guid string) error {
	g, err := windows.GUIDFromString(guid)
	if err != nil {
		return err
	}
	if r, _, _ := procSetActiveScheme.Call(0, uintptr(unsafe.Pointer(&g))); r != 0 {
		return fmt.Errorf("switching the power plan: error %d", r)
	}
	return nil
}

func setOverlay(guid string) error {
	g, err := windows.GUIDFromString(guid)
	if err != nil {
		return err
	}
	if r, _, _ := procSetOverlay.Call(uintptr(unsafe.Pointer(&g))); r != 0 {
		return fmt.Errorf("setting the Windows power mode: error %d", r)
	}
	return nil
}

// ultimatePlans lists the Ultimate Performance plans by `powercfg /list` (cached for a minute).
func ultimatePlans() map[string]bool {
	ultimateMu.Lock()
	defer ultimateMu.Unlock()
	if ultimateGUIDs != nil && time.Since(ultimateChecked) < time.Minute {
		return ultimateGUIDs
	}
	out, err := run(10*time.Second, "powercfg", "/list")
	m := map[string]bool{}
	if err == nil {
		for _, l := range reSchemeLine.FindAllStringSubmatch(out, -1) {
			if strings.Contains(strings.ToLower(l[2]), "ultimate") {
				m["{"+strings.ToUpper(l[1])+"}"] = true
			}
		}
	}
	ultimateGUIDs, ultimateChecked = m, time.Now()
	return m
}

// ultimatePlan returns an Ultimate Performance plan, copying it from Windows' hidden template when none exists.
func ultimatePlan() (string, error) {
	for g := range ultimatePlans() {
		return g, nil
	}
	out, err := run(15*time.Second, "powercfg", "-duplicatescheme", strings.Trim(planUltimateBase, "{}"))
	if err != nil {
		return "", fmt.Errorf("creating the Ultimate Performance plan: %w", err)
	}
	m := reSchemeLine.FindStringSubmatch(out)
	if m == nil {
		return "", fmt.Errorf("creating the Ultimate Performance plan: unexpected reply %q", strings.TrimSpace(out))
	}
	ultimateMu.Lock()
	ultimateGUIDs = nil // re-read next time
	ultimateMu.Unlock()
	return "{" + strings.ToUpper(m[1]) + "}", nil
}

func ultimateActive() bool {
	cur, err := activeScheme()
	return err == nil && ultimatePlans()[cur]
}

// applyWindowsPower puts Windows on the profile's plan, and for the Balanced plan its power mode. Power modes
// only exist on the Balanced plan, so every profile but ultimate goes back to it.
func applyWindowsPower(p profile) error {
	if p.plan == "ultimate" {
		g, err := ultimatePlan()
		if err != nil {
			return err
		}
		return setScheme(g)
	}
	if cur, err := activeScheme(); err != nil || cur != planBalanced {
		if err := setScheme(planBalanced); err != nil {
			return err
		}
	}
	return setOverlay(p.overlay)
}
