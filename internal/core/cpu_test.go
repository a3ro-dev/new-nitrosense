package core

import (
	"errors"
	"testing"
	"time"

	"github.com/a3ro-dev/new-nitrosense/internal/cpusensor"
)

func TestFrozenTracker(t *testing.T) {
	var f frozenTracker
	t0 := time.Unix(1000, 0)
	// the ANV15-51: exactly 25 forever while load swings -> never valid
	for i := 0; i < 100; i++ {
		if f.valid(t0.Add(time.Duration(i)*2*time.Second), 25, float64(i%2)*50, true) {
			t.Fatalf("frozen 25°C marked valid at step %d", i)
		}
	}
	// a sensor that moves is valid
	var g frozenTracker
	g.valid(t0, 50, 10, true)
	if !g.valid(t0.Add(2*time.Second), 52, 10, true) {
		t.Error("moving sensor not valid")
	}
	// ...until it sticks for over a minute while usage varies
	g.valid(t0.Add(3*time.Second), 52, 90, true)
	if g.valid(t0.Add(70*time.Second), 52, 10, true) {
		t.Error("sensor stuck for 67 s under varying load still valid")
	}
	// steady value with steady load is not proof of anything bad
	if !g.valid(t0.Add(72*time.Second), 53, 10, true) {
		t.Error("sensor that moved again should recover")
	}
	if g.valid(t0.Add(80*time.Second), 0, 10, true) {
		t.Error("0°C is a missing sensor")
	}
}

type fakeCPU struct {
	r   cpusensor.Reading
	err error
}

func (f *fakeCPU) Read() (cpusensor.Reading, error) { return f.r, f.err }
func (f *fakeCPU) Close() error                     { return nil }

func TestCPUNowUsesMSRSensorAndFallsBack(t *testing.T) {
	be := &fakeBE{r: reading{CPUTemp: 25, GPUTemp: 55}}
	s := newTest(be)
	fc := &fakeCPU{r: cpusensor.Reading{PackageC: 71, CoreC: []float64{70, 72}, PowerW: 23}}
	s.cpu = fc
	c := s.cpuNow(be.r)
	if !c.valid || c.temp != 71 || c.powerW != 23 || len(c.cores) != 2 {
		t.Errorf("MSR sensor not used: %+v", c)
	}
	fc.err = errors.New("driver gone")
	if c := s.cpuNow(be.r); c.valid || c.temp != 25 {
		t.Errorf("fallback must report the EC value as invalid: %+v", c)
	}
}

func TestControllerUsesRealCPUTempOnlyWhenValid(t *testing.T) {
	// GPU 40°C, EC CPU frozen at 25, real CPU 80°C -> the curve must follow the 80°C
	be := &fakeBE{r: reading{CPUTemp: 25, GPUTemp: 40, SysTemp: 35, HaveUsage: true}}
	s := newTest(be)
	s.cpu = &fakeCPU{r: cpusensor.Reading{PackageC: 80}}
	if err := s.SetFanMode(FanCurve, 0, 0); err != nil {
		t.Fatal(err)
	}
	hot, _ := be.last()
	s.Close()
	// same readings, no real sensor: 25 is ignored, 40°C picks a lower percent
	be2 := &fakeBE{r: reading{CPUTemp: 99, GPUTemp: 40, SysTemp: 35, HaveUsage: true}} // 99 would be hot if trusted
	s2 := newTest(be2)
	if err := s2.SetFanMode(FanCurve, 0, 0); err != nil {
		t.Fatal(err)
	}
	cool, _ := be2.last()
	s2.Close()
	if hot.cpu <= cool.cpu {
		t.Errorf("real CPU 80°C gave %d%%, unvalidated EC value gave %d%%", hot.cpu, cool.cpu)
	}
}
