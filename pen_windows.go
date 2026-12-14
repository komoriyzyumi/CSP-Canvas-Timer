package main

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var registerRaw = u.NewProc("RegisterRawInputDevices")
var rawData = u.NewProc("GetRawInputData")
var rawInfo = u.NewProc("GetRawInputDeviceInfoW")
var hid = syscall.NewLazyDLL("hid.dll")
var hidUsages = hid.NewProc("HidP_GetUsages")
var hidValue = hid.NewProc("HidP_GetUsageValue")

const wmInput = 0x00ff
const wmInputDeviceChange = 0x00fe
const hidSuccess = 0x00110000

type rawDevice struct {
	Page, Usage uint16
	Flags       uint32
	Target      uintptr
}

var rawOK bool
var rawReports, rawContacts, inkContacts uint64
var rawAt time.Time
var pressure uint32
var source string
var penDown bool
var penWindow uintptr
var penSource string
var prepCache = map[uintptr][]byte{}
var diagLabel uintptr

func initRaw() bool {
	// Only the pen top-level collection, not a mouse or touch screen.
	d := rawDevice{0x0d, 0x02, 0x100 | 0x2000, hwnd} // INPUTSINK | DEVNOTIFY
	r, _, _ := registerRaw.Call(uintptr(unsafe.Pointer(&d)), 1, unsafe.Sizeof(d))
	runtime.KeepAlive(&d)
	return r != 0
}
func prep(dev uintptr) []byte {
	if b, ok := prepCache[dev]; ok {
		return b
	}
	var n uint32
	r, _, _ := rawInfo.Call(dev, 0x20000005, 0, uintptr(unsafe.Pointer(&n)))
	if uint32(r) == 0xffffffff || n == 0 || n > 1<<20 {
		return nil
	}
	b := make([]byte, n)
	r, _, _ = rawInfo.Call(dev, 0x20000005, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)))
	if uint32(r) == 0xffffffff {
		return nil
	}
	prepCache[dev] = b
	return b
}
func decodePen(b, desc []byte) (bool, bool, uint32) {
	if len(b) == 0 || len(desc) == 0 {
		return false, false, 0
	}
	var p uint32
	var list [128]uint16
	n := uint32(len(list))
	pp := uintptr(unsafe.Pointer(&desc[0]))
	rp := uintptr(unsafe.Pointer(&b[0]))
	a, _, _ := hidValue.Call(0, 0x0d, 0, 0x30, uintptr(unsafe.Pointer(&p)), pp, rp, uintptr(len(b)))
	c, _, _ := hidUsages.Call(0, 0x0d, 0, uintptr(unsafe.Pointer(&list[0])), uintptr(unsafe.Pointer(&n)), pp, rp, uintptr(len(b)))
	runtime.KeepAlive(b)
	runtime.KeepAlive(desc)
	tip := false
	if uint32(c) == hidSuccess && n <= uint32(len(list)) {
		for _, v := range list[:n] {
			if v == 0x42 || v == 0x45 {
				tip = true
			}
		}
	}
	if uint32(a) != hidSuccess {
		p = 0
	}
	return uint32(a) == hidSuccess || uint32(c) == hidSuccess, tip || p > 0, p
}
func clearPen() { penDown = false; penWindow = 0; penSource = "" }
func penSample(kind string, down bool, p Point, now time.Time) {
	if paused || pending || !validRegion() {
		reset()
		return
	}
	h := current()
	if !inside(h, p) {
		reset()
		return
	}
	if penSource != "" && penSource != kind {
		reset()
	}
	if penDown && penWindow != h {
		reset()
	}
	if lastWindow != 0 && lastWindow != h {
		reset()
	}
	if down {
		if data.Mode == 0 && !penDown {
			track.Reset()
		}
		penDown = true
		penWindow = h
		penSource = kind
		markAt(h, now)
	} else if penDown && penWindow == h {
		// A release is the end of the actual contact, not an idle interval.
		if data.Mode == 0 {
			markAt(h, now)
			track.Reset()
		}
		clearPen()
	}
}
func onRaw(handle uintptr) {
	var n uint32
	r, _, _ := rawData.Call(handle, 0x10000003, 0, uintptr(unsafe.Pointer(&n)), 24)
	if uint32(r) == 0xffffffff || n < 32 || n > 1<<20 {
		return
	}
	b := make([]byte, n)
	r, _, _ = rawData.Call(handle, 0x10000003, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)), 24)
	if uint32(r) == 0xffffffff || r < 32 || r > uintptr(len(b)) {
		return
	}
	b = b[:int(r)]
	if binary.LittleEndian.Uint32(b) != 2 {
		return
	} // RIM_TYPEHID
	dev := uintptr(binary.LittleEndian.Uint64(b[8:16]))
	sz := uint64(binary.LittleEndian.Uint32(b[24:28]))
	count := uint64(binary.LittleEndian.Uint32(b[28:32]))
	if sz == 0 || count == 0 || count > uint64(len(b)-32)/sz {
		return
	}
	desc := prep(dev)
	var pos Point
	ok, _, _ := getcursor.Call(uintptr(unsafe.Pointer(&pos)))
	now := time.Now()
	for i := uint64(0); i < count; i++ {
		rawReports++
		known, down, p := decodePen(b[32+i*sz:32+(i+1)*sz], desc)
		if !known {
			continue
		}
		if penSource == "Ink" {
			reset()
		}
		rawAt = now
		pressure = p
		source = "HID"
		if down {
			rawContacts++
		}
		if ok != 0 {
			penSample("HID", down, pos, now)
		}
	}
}
func inkEvent(w uintptr, m *Mouse) {
	// Microsoft signature identifies pen-promoted mouse messages. Exclude touch.
	if !isInkPen(m.Extra) {
		return
	}
	now := time.Now()
	if !rawAt.IsZero() && now.Sub(rawAt) < time.Second {
		return
	}
	if penSource == "HID" {
		reset()
	}
	switch w {
	case wmLDown:
		inkContacts++
		source = "Ink"
		pressure = 0
		penSample("Ink", true, m.Pt, now)
	case wmMouseMove:
		if penDown && penSource == "Ink" {
			inkContacts++
			penSample("Ink", true, m.Pt, now)
		}
	case wmLUp:
		if penDown && penSource == "Ink" {
			penSample("Ink", false, m.Pt, now)
		}
	}
}
func diagText() string {
	s := source
	if s == "" {
		s = "尚未辨識"
	}
	return fmt.Sprintf("筆訊號 %s｜HID %d / 接觸 %d｜Ink %d", s, rawReports, rawContacts, inkContacts)
}
