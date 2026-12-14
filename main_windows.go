package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var u = syscall.NewLazyDLL("user32.dll")
var k = syscall.NewLazyDLL("kernel32.dll")
var g = syscall.NewLazyDLL("gdi32.dll")
var regClass = u.NewProc("RegisterClassExW")
var create = u.NewProc("CreateWindowExW")
var def = u.NewProc("DefWindowProcW")
var show = u.NewProc("ShowWindow")
var update = u.NewProc("UpdateWindow")
var getmsg = u.NewProc("GetMessageW")
var translate = u.NewProc("TranslateMessage")
var dispatch = u.NewProc("DispatchMessageW")
var postquit = u.NewProc("PostQuitMessage")
var settext = u.NewProc("SetWindowTextW")
var send = u.NewProc("SendMessageW")
var timer = u.NewProc("SetTimer")
var killtimer = u.NewProc("KillTimer")
var fg = u.NewProc("GetForegroundWindow")
var getpid = u.NewProc("GetWindowThreadProcessId")
var getcursor = u.NewProc("GetCursorPos")
var clientrect = u.NewProc("GetClientRect")
var screenclient = u.NewProc("ScreenToClient")
var windowpoint = u.NewProc("WindowFromPoint")
var ancestor = u.NewProc("GetAncestor")
var registerhot = u.NewProc("RegisterHotKey")
var unregisterhot = u.NewProc("UnregisterHotKey")
var sethook = u.NewProc("SetWindowsHookExW")
var unhook = u.NewProc("UnhookWindowsHookEx")
var nexthook = u.NewProc("CallNextHookEx")
var boxmsg = u.NewProc("MessageBoxW")
var instance = k.NewProc("GetModuleHandleW")
var openprocess = k.NewProc("OpenProcess")
var closehandle = k.NewProc("CloseHandle")
var queryimage = k.NewProc("QueryFullProcessImageNameW")
var createfont = g.NewProc("CreateFontW")
var deleteobject = g.NewProc("DeleteObject")
var createMutex = k.NewProc("CreateMutexW")

type Point struct{ X, Y int32 }
type Rect struct{ L, T, R, B int32 }
type WClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	IconSm                             uintptr
}
type Msg struct {
	H       uintptr
	M       uint32
	W, L    uintptr
	Time    uint32
	Pt      Point
	Private uint32
}
type Mouse struct {
	Pt                Point
	Data, Flags, Time uint32
	Extra             uintptr
}
type Region struct{ X1, Y1, X2, Y2, W, H int32 }
type Disk struct {
	Region Region
	Gap    int
	Mode   int // 0: only contact; 1: gaps between contacts
	Days   map[string]int64
}

var data Disk
var track Tracker
var folder string
var hwnd, hook, font, bigfont uintptr
var statusLabel, todayLabel, sessionLabel, regionLabel, gapLabel, pauseBtn uintptr
var paused bool
var lastWindow, heldWindow uintptr
var held uint32
var pending bool
var p1 Point
var pwin uintptr
var psize Rect
var lastPos Point
var havePos bool
var lastSave time.Time
var dirty bool
var errorText, notice string
var cachePID uint32
var cacheWindow uintptr
var cacheOK bool
var cacheAt time.Time

const (
	wmDestroy   = 2
	wmCommand   = 0x111
	wmTimer     = 0x113
	wmHotkey    = 0x312
	wmSetFont   = 0x30
	wmMouseMove = 0x200
	wmLDown     = 0x201
	wmLUp       = 0x202
	wmRDown     = 0x204
	wmRUp       = 0x205
	wmMDown     = 0x207
	wmMUp       = 0x208
	wmWheel     = 0x20a
	wmHWheel    = 0x20e
)

var staticStrings = map[string]*uint16{}

func ptr(s string) uintptr {
	p := staticStrings[s]
	if p == nil {
		p, _ = syscall.UTF16PtrFromString(s)
		staticStrings[s] = p
	}
	return uintptr(unsafe.Pointer(p))
}
func set(h uintptr, s string) {
	if h != 0 {
		p, _ := syscall.UTF16PtrFromString(s)
		settext.Call(h, uintptr(unsafe.Pointer(p)))
		runtime.KeepAlive(p)
	}
}
func alert(s string) {
	p, _ := syscall.UTF16PtrFromString(s)
	boxmsg.Call(hwnd, uintptr(unsafe.Pointer(p)), ptr("CSP Canvas Timer"), 0x40)
	runtime.KeepAlive(p)
}
func clock(n int64) string {
	s := n / int64(time.Second)
	return fmt.Sprintf("%02d:%02d:%02d", s/3600, s/60%60, s%60)
}
func reset() {
	track.Reset()
	lastWindow = 0
	held = 0
	heldWindow = 0
	havePos = false
	clearPen()
}
func save() {
	data.Days = track.Days
	b, e := json.MarshalIndent(data, "", "  ")
	if e == nil {
		e = os.WriteFile(filepath.Join(folder, "data.tmp"), b, 0600)
	}
	if e == nil {
		e = os.Rename(filepath.Join(folder, "data.tmp"), filepath.Join(folder, "data.json"))
	}
	if e != nil {
		errorText = "儲存失敗：" + e.Error()
		return
	}
	dirty = false
	lastSave = time.Now()
	errorText = ""
}
func export() {
	save()
	f, e := os.Create(filepath.Join(folder, "daily.csv"))
	if e != nil {
		alert(e.Error())
		return
	}
	_, _ = f.WriteString("\ufeff")
	w := csv.NewWriter(f)
	_ = w.Write([]string{"日期", "有效作業時間", "有效秒數"})
	keys := []string{}
	for d := range track.Days {
		keys = append(keys, d)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(keys)))
	for _, d := range keys {
		n := track.Days[d]
		_ = w.Write([]string{d, clock(n), strconv.FormatFloat(float64(n)/1e9, 'f', 3, 64)})
	}
	w.Flush()
	e = w.Error()
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		alert(e.Error())
		return
	}
	_ = exec.Command("explorer.exe", folder).Start()
	notice = "已匯出 daily.csv"
}
func csp(h uintptr) bool {
	if h == 0 {
		return false
	}
	var pid uint32
	getpid.Call(h, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return false
	}
	now := time.Now()
	if h == cacheWindow && pid == cachePID && now.Sub(cacheAt) < time.Second {
		return cacheOK
	}
	cacheWindow = h
	cachePID = pid
	cacheAt = now
	cacheOK = false
	ph, _, _ := openprocess.Call(0x1000, 0, uintptr(pid))
	if ph == 0 {
		return false
	}
	defer closehandle.Call(ph)
	var buf [1024]uint16
	n := uint32(len(buf))
	r, _, _ := queryimage.Call(ph, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if r != 0 {
		name := strings.ToLower(filepath.Base(syscall.UTF16ToString(buf[:n])))
		cacheOK = name == "clipstudiopaint.exe" || name == "clip studio paint.exe"
	}
	return cacheOK
}
func current() uintptr { h, _, _ := fg.Call(); return h }
func client(h uintptr, p Point) (Point, Rect, bool) {
	var r Rect
	ok, _, _ := clientrect.Call(h, uintptr(unsafe.Pointer(&r)))
	if ok == 0 {
		return p, r, false
	}
	ok, _, _ = screenclient.Call(h, uintptr(unsafe.Pointer(&p)))
	return p, r, ok != 0
}
func rootAt(p Point) uintptr {
	v := uintptr(uint64(uint32(p.X)) | uint64(uint32(p.Y))<<32)
	h, _, _ := windowpoint.Call(v)
	r, _, _ := ancestor.Call(h, 2)
	return r
}
func validRegion() bool { r := data.Region; return r.X2 > r.X1 && r.Y2 > r.Y1 && r.W > 0 && r.H > 0 }
func inside(h uintptr, p Point) bool {
	if !validRegion() || !csp(h) || rootAt(p) != h {
		return false
	}
	q, r, ok := client(h, p)
	z := data.Region
	return ok && r.R == z.W && r.B == z.H && q.X >= z.X1 && q.X < z.X2 && q.Y >= z.Y1 && q.Y < z.Y2
}
func markAt(h uintptr, now time.Time) {
	if paused || pending {
		return
	}
	if lastWindow != h {
		track.Reset()
		lastWindow = h
	}
	old := track.Session
	track.Event(now)
	if track.Session != old {
		dirty = true
	}
}
func mouseproc(n int32, w, l uintptr) uintptr {
	if n >= 0 && l != 0 {
		inkEvent(w, (*Mouse)(unsafe.Pointer(l)))
	}
	r, _, _ := nexthook.Call(hook, uintptr(n), w, l)
	return r
}
func calibrate(id uintptr) {
	h := current()
	var p Point
	getcursor.Call(uintptr(unsafe.Pointer(&p)))
	q, r, ok := client(h, p)
	if !ok || !csp(h) || rootAt(p) != h || q.X < 0 || q.Y < 0 || q.X >= r.R || q.Y >= r.B {
		notice = "校準失敗：請將 CSP 畫布置於前景。"
		return
	}
	if id == 1 {
		reset()
		p1 = q
		pwin = h
		psize = r
		pending = true
		notice = "已記左上角；移至右下角按 Ctrl+Alt+F9。"
		return
	}
	if !pending || pwin != h || psize != r || q.X-p1.X < 30 || q.Y-p1.Y < 30 {
		notice = "校準失敗：先用 F8 設定左上，再用 F9 設定右下。"
		return
	}
	data.Region = Region{p1.X, p1.Y, q.X + 1, q.Y + 1, r.R, r.B}
	pending = false
	reset()
	notice = "畫布校準完成。"
	dirty = true
	save()
}
func ui() {
	now := time.Now()
	h := current()
	if lastWindow != 0 && h != lastWindow {
		reset()
	}
	if !track.Last.IsZero() && now.Sub(track.Last) > track.Limit {
		reset()
	}
	set(todayLabel, "今日有效作業  "+clock(track.Days[now.Format("2006-01-02")]))
	set(sessionLabel, "本次啟動  "+clock(track.Session))
	if data.Mode == 0 {
		set(gapLabel, "模式：只計筆尖接觸（預設）")
	} else {
		set(gapLabel, fmt.Sprintf("模式：筆觸間隔 %d 秒（超過整段不計）", data.Gap))
	}
	set(diagLabel, diagText())
	z := data.Region
	if validRegion() {
		set(regionLabel, fmt.Sprintf("畫布區域：已設定 %d × %d px", z.X2-z.X1, z.Y2-z.Y1))
	} else {
		set(regionLabel, "畫布區域：尚未設定")
	}
	s := "等待數位筆接觸"
	switch {
	case hook == 0 && !rawOK:
		s = "偵測無法啟動（無法計時）"
	case paused:
		s = "已手動暫停"
	case pending:
		s = "校準中（暫停計時）"
	case !validRegion():
		s = "請先校準畫布"
	case !csp(h):
		s = "非 CSP 前景｜暫停"
	default:
		var r Rect
		clientrect.Call(h, uintptr(unsafe.Pointer(&r)))
		if r.R != z.W || r.B != z.H {
			s = "CSP 視窗大小已變更｜請重新校準"
			reset()
		} else if !track.Last.IsZero() {
			if penDown {
				s = "偵測到筆尖接觸"
			} else {
				s = "等待下一次筆觸"
			}
		}
	}
	if errorText != "" {
		s = errorText
	} else if notice != "" {
		s += "  /  " + notice
	}
	set(statusLabel, s)
	if dirty && now.Sub(lastSave) >= 5*time.Second {
		save()
	}
}
func ctrl(class, label string, x, y, w, h, id int, style uintptr, f uintptr) uintptr {
	v, _, _ := create.Call(0, ptr(class), ptr(label), style, uintptr(x), uintptr(y), uintptr(w), uintptr(h), hwnd, uintptr(id), 0, 0)
	if f != 0 {
		send.Call(v, wmSetFont, f, 1)
	}
	return v
}
func static(s string, x, y, w, h int, f uintptr) uintptr {
	return ctrl("STATIC", s, x, y, w, h, 0, 0x50000000, f)
}
func btn(s string, x, y, w, h, id int) uintptr {
	return ctrl("BUTTON", s, x, y, w, h, id, 0x50010000, font)
}
func wnd(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case wmInput:
		onRaw(l)
		// DefWindowProc handles foreground raw-input cleanup.
	case wmInputDeviceChange:
		delete(prepCache, l)
		reset()
		rawAt = time.Time{}
	case wmTimer:
		ui()
		return 0
	case wmHotkey:
		calibrate(w)
		ui()
		return 0
	case wmCommand:
		switch w & 0xffff {
		case 10:
			paused = !paused
			reset()
			notice = ""
			if paused {
				set(pauseBtn, "繼續紀錄")
			} else {
				set(pauseBtn, "暫停紀錄")
			}
		case 11:
			pending = false
			reset()
			notice = ""
			data.Region = Region{}
			dirty = true
			save()
		case 12:
			export()
		case 13:
			data.Gap = 5
		case 14:
			data.Gap = 15
		case 15:
			data.Gap = 30
		case 16:
			data.Gap = 60
		case 18:
			data.Mode = 0
			track.Limit = time.Second
			reset()
			dirty = true
			save()
		case 17:
			pending = false
			reset()
			notice = "已取消校準"
		}
		if w&0xffff >= 13 && w&0xffff <= 16 {
			data.Mode = 1
			track.Limit = time.Duration(data.Gap) * time.Second
			reset()
			dirty = true
			save()
		}
		ui()
		return 0
	case wmDestroy:
		killtimer.Call(h, 1)
		unregisterhot.Call(h, 1)
		unregisterhot.Call(h, 2)
		if hook != 0 {
			unhook.Call(hook)
		}
		if dirty {
			save()
		}
		postquit.Call(0)
		return 0
	}
	r, _, _ := def.Call(h, uintptr(m), w, l)
	return r
}
func main() {
	runtime.LockOSThread()
	dpi := u.NewProc("SetProcessDpiAwarenessContext")
	if dpi.Find() == nil {
		if ok, _, _ := dpi.Call(^uintptr(3)); ok == 0 {
			u.NewProc("SetProcessDPIAware").Call()
		}
	} else {
		u.NewProc("SetProcessDPIAware").Call()
	}
	mutex, _, e := createMutex.Call(0, 0, ptr("Local\\CSPCanvasTimer_1"))
	if e == syscall.Errno(183) {
		alert("程式已在執行中。請從工作列開啟。")
		return
	}
	if mutex != 0 {
		defer closehandle.Call(mutex)
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserConfigDir()
	}
	folder = filepath.Join(base, "CSPCanvasTimer")
	if e := os.MkdirAll(folder, 0700); e != nil {
		alert(e.Error())
		return
	}
	data = Disk{Gap: 15, Days: map[string]int64{}}
	if b, e := os.ReadFile(filepath.Join(folder, "data.json")); e == nil {
		if json.Unmarshal(b, &data) != nil {
			alert("紀錄檔格式錯誤。為避免覆蓋資料，程式已停止。")
			return
		}
	} else if !os.IsNotExist(e) {
		alert(e.Error())
		return
	}
	if data.Gap != 5 && data.Gap != 15 && data.Gap != 30 && data.Gap != 60 {
		data.Gap = 15
	}
	if data.Days == nil {
		data.Days = map[string]int64{}
	}
	track = Tracker{Limit: time.Duration(data.Gap) * time.Second, Days: data.Days}
	if data.Mode != 1 {
		data.Mode = 0
		track.Limit = time.Second
	}
	lastSave = time.Now()
	inst, _, _ := instance.Call(0)
	cursor, _, _ := u.NewProc("LoadCursorW").Call(0, 32512)
	name, _ := syscall.UTF16PtrFromString("CSPCanvasTimerWindow")
	wc := WClass{Size: uint32(unsafe.Sizeof(WClass{})), Proc: syscall.NewCallback(wnd), Instance: inst, Cursor: cursor, Background: 16, Name: name}
	a, _, _ := regClass.Call(uintptr(unsafe.Pointer(&wc)))
	if a == 0 {
		alert("視窗註冊失敗")
		return
	}
	hwnd, _, _ = create.Call(0, uintptr(unsafe.Pointer(name)), ptr("CSP Canvas Timer  •  數位筆計時器 v0.2"), 0x00CA0000, 100, 100, 568, 524, 0, 0, inst, 0)
	if hwnd == 0 {
		alert("無法建立視窗")
		return
	}
	font, _, _ = createfont.Call(^uintptr(17), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, ptr("Microsoft JhengHei UI"))
	bigfont, _, _ = createfont.Call(^uintptr(27), 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 5, 0, ptr("Microsoft JhengHei UI"))
	defer deleteobject.Call(font)
	defer deleteobject.Call(bigfont)
	todayLabel = static("", 20, 18, 520, 42, bigfont)
	sessionLabel = static("", 22, 67, 520, 27, font)
	statusLabel = static("", 22, 102, 520, 52, font)
	regionLabel = static("", 22, 159, 520, 25, font)
	static("在 CSP 內，將筆尖或游標移至畫布左上角：Ctrl+Alt+F8", 22, 188, 520, 25, font)
	static("移至畫布右下角：Ctrl+Alt+F9（排除工具列、時間軸）", 22, 215, 520, 25, font)
	btn("清除區域", 22, 246, 115, 32, 11)
	btn("取消校準", 146, 246, 115, 32, 17)
	diagLabel = static("", 22, 282, 520, 25, font)
	gapLabel = static("", 22, 310, 520, 25, font)
	btn("只計接觸", 22, 338, 106, 32, 18)
	btn("5 秒", 138, 338, 75, 32, 13)
	btn("15 秒", 219, 338, 75, 32, 14)
	btn("30 秒", 300, 338, 75, 32, 15)
	btn("60 秒", 381, 338, 75, 32, 16)
	pauseBtn = btn("暫停紀錄", 22, 393, 150, 36, 10)
	btn("匯出 CSV / 開啟資料夾", 182, 393, 245, 36, 12)
	r1, _, _ := registerhot.Call(hwnd, 1, 0x4003, 0x77)
	r2, _, _ := registerhot.Call(hwnd, 2, 0x4003, 0x78)
	if r1 == 0 || r2 == 0 {
		alert("校準快捷鍵註冊失敗。請關閉占用 Ctrl+Alt+F8/F9 的程式後重新啟動。")
	}
	rawOK = initRaw()
	hook, _, _ = sethook.Call(14, syscall.NewCallback(mouseproc), inst, 0)
	if hook == 0 && !rawOK {
		alert("數位筆事件監聽失敗。")
	}
	timer.Call(hwnd, 1, 200, 0)
	ui()
	show.Call(hwnd, 5)
	update.Call(hwnd)
	var msg Msg
	for {
		r, _, _ := getmsg.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		translate.Call(uintptr(unsafe.Pointer(&msg)))
		dispatch.Call(uintptr(unsafe.Pointer(&msg)))
	}
}
