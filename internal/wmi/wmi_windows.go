//go:build windows

package wmi

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

// winCaller drives root\WMI AcerGamingFunction through the SWbem scripting objects.
// COM is apartment-bound: New locks the calling goroutine to its OS thread, so use the Client from that goroutine only.
type winCaller struct {
	locator, svc, obj *ole.IDispatch
}

// New connects to root\WMI and picks the first AcerGamingFunction instance.
func New() (*Client, error) {
	runtime.LockOSThread()
	// S_FALSE (already initialised on this thread) is fine.
	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
		if oe, ok := err.(*ole.OleError); !ok || oe.Code() != 1 {
			return nil, err
		}
	}
	w := &winCaller{}
	unk, err := oleutil.CreateObject("WbemScripting.SWbemLocator")
	if err != nil {
		return nil, wrap(err)
	}
	defer unk.Release()
	if w.locator, err = unk.QueryInterface(ole.IID_IDispatch); err != nil {
		return nil, wrap(err)
	}
	if w.svc, err = dispatch(oleutil.CallMethod(w.locator, "ConnectServer", ".", `root\WMI`)); err != nil {
		w.Close()
		return nil, wrap(err)
	}
	// flags 0x10 = return immediately, but not forward-only, so ItemIndex works.
	set, err := dispatch(oleutil.CallMethod(w.svc, "ExecQuery", "SELECT * FROM AcerGamingFunction", "WQL", 0x10))
	if err != nil {
		w.Close()
		return nil, wrap(err)
	}
	defer set.Release()
	if w.obj, err = dispatch(oleutil.CallMethod(set, "ItemIndex", 0)); err != nil {
		w.Close()
		return nil, fmt.Errorf("wmi: no AcerGamingFunction instance (not an Acer gaming laptop?): %w", wrap(err))
	}
	return &Client{c: w}, nil
}

func dispatch(v *ole.VARIANT, err error) (*ole.IDispatch, error) {
	if err != nil {
		return nil, err
	}
	return v.ToIDispatch(), nil // owned by the caller; Release when done
}

func wrap(err error) error {
	s := strings.ToLower(err.Error())
	for _, m := range []string{"access denied", "access is denied", "0x80041003", "0x80070005"} {
		if strings.Contains(s, m) {
			return fmt.Errorf("%w (%v)", ErrAccessDenied, err)
		}
	}
	return err
}

func (w *winCaller) Close() {
	for _, d := range []*ole.IDispatch{w.obj, w.svc, w.locator} {
		if d != nil {
			d.Release()
		}
	}
	w.obj, w.svc, w.locator = nil, nil, nil
}

// Call executes one method. Set* methods take gmInput as uint64 (WMI scripting carries uint64 as a decimal string).
func (w *winCaller) Call(method string, in uint64) (uint64, error) {
	var rel []*ole.IDispatch
	defer func() {
		for _, d := range rel {
			d.Release()
		}
	}()
	step := func(parent *ole.IDispatch, name string, args ...interface{}) (*ole.IDispatch, error) {
		d, err := dispatch(oleutil.CallMethod(parent, name, args...))
		if d != nil {
			rel = append(rel, d)
		}
		return d, err
	}
	prop := func(parent *ole.IDispatch, name string) (*ole.IDispatch, error) {
		d, err := dispatch(oleutil.GetProperty(parent, name))
		if d != nil {
			rel = append(rel, d)
		}
		return d, err
	}
	methods, err := prop(w.obj, "Methods_")
	if err != nil {
		return 0, wrap(err)
	}
	m, err := step(methods, "Item", method)
	if err != nil {
		return 0, wrap(err)
	}
	inDef, err := prop(m, "InParameters")
	if err != nil {
		return 0, wrap(err)
	}
	params, err := step(inDef, "SpawnInstance_")
	if err != nil {
		return 0, wrap(err)
	}
	props, err := prop(params, "Properties_")
	if err != nil {
		return 0, wrap(err)
	}
	gmIn, err := step(props, "Item", "gmInput")
	if err != nil {
		return 0, wrap(err)
	}
	var val interface{} = int32(in) // Get*: uint32 (all known inputs fit in 31 bits)
	if strings.HasPrefix(method, "Set") {
		val = strconv.FormatUint(in, 10)
	}
	if _, err = oleutil.PutProperty(gmIn, "Value", val); err != nil {
		return 0, wrap(err)
	}
	res, err := step(w.obj, "ExecMethod_", method, params)
	if err != nil {
		return 0, wrap(err)
	}
	outProps, err := prop(res, "Properties_")
	if err != nil {
		return 0, wrap(err)
	}
	gmOut, err := step(outProps, "Item", "gmOutput")
	if err != nil {
		return 0, wrap(err)
	}
	v, err := oleutil.GetProperty(gmOut, "Value")
	if err != nil {
		return 0, wrap(err)
	}
	defer v.Clear()
	return toU64(v.Value())
}

func toU64(v interface{}) (uint64, error) {
	switch x := v.(type) {
	case string:
		return strconv.ParseUint(x, 10, 64)
	case int32:
		return uint64(uint32(x)), nil
	case uint32:
		return uint64(x), nil
	case int64:
		return uint64(x), nil
	case uint64:
		return x, nil
	}
	return 0, fmt.Errorf("wmi: unexpected gmOutput type %T", v)
}
