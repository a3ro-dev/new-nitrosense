package cpusensor

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestThermDecode(t *testing.T) {
	// i5-13420H style: TjMax 100 (0x64 in bits 23:16)
	if got := TjMax(0x0064_0000); got != 100 {
		t.Errorf("TjMax = %v", got)
	}
	// valid bit set, 37 below TjMax -> 63°C
	if temp, ok := ThermTemp(100, 1<<31|37<<16); !ok || temp != 63 {
		t.Errorf("ThermTemp = %v %v", temp, ok)
	}
	// valid bit clear: ignore the (garbage) readout
	if _, ok := ThermTemp(100, 37<<16); ok {
		t.Error("reading without the valid bit accepted")
	}
	// bits outside 22:16 must not leak in (bit 23 is the resolution field)
	if temp, _ := ThermTemp(100, 1<<31|1<<23|10<<16); temp != 90 {
		t.Errorf("bit 23 leaked: %v", temp)
	}
}

func TestEnergyAndWatts(t *testing.T) {
	// ESU 14 (bits 12:8) is the common 61.04 µJ client value
	u := EnergyUnitJ(0xA0E03)
	if math.Abs(u-1.0/16384) > 1e-12 {
		t.Errorf("unit = %v", u)
	}
	if w := Watts(1000, 1000+16384*10, u, time.Second); math.Abs(w-10) > 1e-9 {
		t.Errorf("10 J in 1 s = %v W", w)
	}
	// counter wrapped between samples: 0xFFFFFFF0 -> 0x10 is 32 ticks
	if w := Watts(0xFFFFFFF0, 0x10, 1, time.Second); w != 32 {
		t.Errorf("wrap = %v W", w)
	}
	if Watts(1, 2, 1, 0) != 0 {
		t.Error("zero window must give 0 W, not Inf")
	}
}

type fakeMSR struct {
	vals  map[uint32]uint64
	cores []int
	fail  map[uint32]bool
}

func (f *fakeMSR) ReadMSR(cpu int, msr uint32) (uint64, error) {
	if f.fail[msr] {
		return 0, errors.New("denied")
	}
	return f.vals[msr], nil
}
func (f *fakeMSR) Cores() []int { return f.cores }
func (f *fakeMSR) Close() error { return nil }

func TestSensorReads(t *testing.T) {
	f := &fakeMSR{cores: []int{0, 2, 4}, vals: map[uint32]uint64{
		msrTempTarget:     0x64 << 16,
		msrThermStatus:    1<<31 | 40<<16, // every core 60°C
		msrPkgThermStatus: 1<<31 | 30<<16, // package 70°C
		msrRAPLUnit:       14 << 8,
		msrPkgEnergy:      0,
	}}
	s, err := newSensor(f)
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Read()
	if err != nil {
		t.Fatal(err)
	}
	if r.PackageC != 70 || len(r.CoreC) != 3 || r.CoreC[0] != 60 {
		t.Errorf("reading = %+v", r)
	}
	if r.PowerW != 0 { // counter did not move
		t.Errorf("power = %v", r.PowerW)
	}
	// mutating a returned slice must not corrupt the cache
	r.CoreC[0] = -1
	if r2, _ := s.Read(); r2.CoreC[0] != 60 {
		t.Error("cached reading aliased")
	}
}

func TestSensorFallsBackToHottestCoreAndRejectsNoData(t *testing.T) {
	f := &fakeMSR{cores: []int{0}, vals: map[uint32]uint64{msrThermStatus: 1<<31 | 20<<16}, fail: map[uint32]bool{msrPkgThermStatus: true}}
	s, err := newSensor(f)
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := s.Read(); r.PackageC != 80 { // TjMax unreadable -> default 100
		t.Errorf("package = %v", r.PackageC)
	}
	dead := &fakeMSR{cores: []int{0}, vals: map[uint32]uint64{}}
	if _, err := newSensor(dead); !errors.Is(err, ErrUnavailable) {
		t.Errorf("no valid thermal reading must be ErrUnavailable, got %v", err)
	}
}
