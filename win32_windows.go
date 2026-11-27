//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	pRegisterClassExW     = user32.NewProc("RegisterClassExW")
	pCreateWindowExW      = user32.NewProc("CreateWindowExW")
	pDefWindowProcW       = user32.NewProc("DefWindowProcW")
	pGetMessageW          = user32.NewProc("GetMessageW")
	pTranslateMessage     = user32.NewProc("TranslateMessage")
	pDispatchMessageW     = user32.NewProc("DispatchMessageW")
	pIsDialogMessageW     = user32.NewProc("IsDialogMessageW")
	pPostQuitMessage      = user32.NewProc("PostQuitMessage")
	pSendMessageW         = user32.NewProc("SendMessageW")
	pSetWindowTextW       = user32.NewProc("SetWindowTextW")
	pGetWindowTextW       = user32.NewProc("GetWindowTextW")
	pGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
	pMoveWindow           = user32.NewProc("MoveWindow")
	pShowWindow           = user32.NewProc("ShowWindow")
	pUpdateWindow         = user32.NewProc("UpdateWindow")
	pLoadCursorW          = user32.NewProc("LoadCursorW")
	pLoadIconW            = user32.NewProc("LoadIconW")
	pMessageBoxW          = user32.NewProc("MessageBoxW")
	pGetClientRect        = user32.NewProc("GetClientRect")
	pEnableWindow         = user32.NewProc("EnableWindow")
	pSetProcessDPIAware   = user32.NewProc("SetProcessDPIAware")
	pGetDC                = user32.NewProc("GetDC")
	pReleaseDC            = user32.NewProc("ReleaseDC")
	pGetSysColorBrush     = user32.NewProc("GetSysColorBrush")
	pGetSysColor          = user32.NewProc("GetSysColor")
	pSetFocus             = user32.NewProc("SetFocus")
	pGetDlgItem           = user32.NewProc("GetDlgItem")

	pCreateFontW    = gdi32.NewProc("CreateFontW")
	pGetDeviceCaps  = gdi32.NewProc("GetDeviceCaps")
	pSetBkColor     = gdi32.NewProc("SetBkColor")
	pSetTextColor   = gdi32.NewProc("SetTextColor")
	pGetStockObject = gdi32.NewProc("GetStockObject")

	pGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	pCreateActCtxW    = kernel32.NewProc("CreateActCtxW")
	pActivateActCtx   = kernel32.NewProc("ActivateActCtx")

	pInitCommonControlsEx = comctl32.NewProc("InitCommonControlsEx")

	pShellExecuteW    = shell32.NewProc("ShellExecuteW")
	pSHGetFolderPathW = shell32.NewProc("SHGetFolderPathW")
)

const (
	WS_OVERLAPPEDWINDOW = 0x00CF0000
	WS_CHILD            = 0x40000000
	WS_VISIBLE          = 0x10000000
	WS_TABSTOP          = 0x00010000
	WS_BORDER           = 0x00800000
	WS_VSCROLL          = 0x00200000
	WS_CLIPCHILDREN     = 0x02000000
	WS_EX_CLIENTEDGE    = 0x00000200
	WS_EX_CONTROLPARENT = 0x00010000

	ES_AUTOHSCROLL = 0x0080
	ES_AUTOVSCROLL = 0x0040
	ES_MULTILINE   = 0x0004
	ES_WANTRETURN  = 0x1000
	ES_RIGHT       = 0x0002

	BS_PUSHBUTTON    = 0x0
	BS_DEFPUSHBUTTON = 0x1

	CBS_DROPDOWN      = 0x0002
	CBS_AUTOHSCROLL   = 0x0040
	CB_ADDSTRING      = 0x0143
	CB_RESETCONTENT   = 0x014B
	CB_SETEXTENDEDUI  = 0x0155
	CB_SETMINVISIBLE  = 0x1701
	SS_LEFT           = 0x0
	SS_RIGHT          = 0x2
	SS_LEFTNOWORDWRAP = 0xC

	WM_DESTROY        = 0x0002
	WM_SIZE           = 0x0005
	WM_CLOSE          = 0x0010
	WM_SETFONT        = 0x0030
	WM_NOTIFY         = 0x004E
	WM_COMMAND        = 0x0111
	WM_CTLCOLORSTATIC = 0x0138
	WM_GETMINMAXINFO  = 0x0024

	SW_SHOW          = 5
	SW_SHOWNORMAL    = 1
	IDC_ARROW        = 32512
	IDI_APPLICATION  = 32512
	COLOR_WINDOW     = 5
	COLOR_WINDOWTEXT = 8
	COLOR_GRAYTEXT   = 17
	LOGPIXELSY       = 90

	MB_OK              = 0x0
	MB_YESNO           = 0x4
	MB_ICONERROR       = 0x10
	MB_ICONQUESTION    = 0x20
	MB_ICONWARNING     = 0x30
	MB_ICONINFORMATION = 0x40
	IDYES              = 6
	IDOK               = 1

	// common controls
	ICC_LISTVIEW_CLASSES = 0x1
	ICC_DATE_CLASSES     = 0x100
	ICC_STANDARD_CLASSES = 0x4000

	LVS_REPORT                   = 0x0001
	LVS_SINGLESEL                = 0x0004
	LVS_SHOWSELALWAYS            = 0x0008
	LVS_EX_GRIDLINES             = 0x0001
	LVS_EX_FULLROWSELECT         = 0x0020
	LVS_EX_DOUBLEBUFFER          = 0x00010000
	LVM_SETEXTENDEDLISTVIEWSTYLE = 0x1036
	LVM_INSERTCOLUMNW            = 0x1061
	LVM_SETCOLUMNWIDTH           = 0x101E
	LVM_INSERTITEMW              = 0x104D
	LVM_SETITEMTEXTW             = 0x1074
	LVM_DELETEALLITEMS           = 0x1009
	LVM_GETNEXTITEM              = 0x100C
	LVM_SETITEMSTATE             = 0x102B
	LVM_ENSUREVISIBLE            = 0x1013
	LVNI_SELECTED                = 0x2
	LVIF_TEXT                    = 0x1
	LVIF_PARAM                   = 0x4
	LVIF_STATE                   = 0x8
	LVIS_SELECTED                = 0x2
	LVIS_FOCUSED                 = 0x1
	LVCF_FMT                     = 0x1
	LVCF_WIDTH                   = 0x2
	LVCF_TEXT                    = 0x4
	LVCFMT_LEFT                  = 0
	LVCFMT_RIGHT                 = 1
	LVN_ITEMCHANGED              = -101

	DTS_UPDOWN         = 0x0001
	DTS_TIMEFORMAT     = 0x0009
	DTM_GETSYSTEMTIME  = 0x1001
	DTM_SETSYSTEMTIME  = 0x1002
	DTM_SETFORMATW     = 0x1032
	DTN_DATETIMECHANGE = -759
	GDT_VALID          = 0

	CSIDL_PERSONAL = 5
)

type POINT struct{ X, Y int32 }
type RECT struct{ Left, Top, Right, Bottom int32 }

type MSG struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
	Private uint32
}

type WNDCLASSEXW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type INITCOMMONCONTROLSEX struct {
	DwSize uint32
	DwICC  uint32
}

type ACTCTXW struct {
	CbSize                 uint32
	DwFlags                uint32
	LpSource               *uint16
	WProcessorArchitecture uint16
	WLangId                uint16
	LpAssemblyDirectory    *uint16
	LpResourceName         *uint16
	LpApplicationName      *uint16
	HModule                uintptr
}

type NMHDR struct {
	HwndFrom uintptr
	IdFrom   uintptr
	Code     int32
}

type NMLISTVIEW struct {
	Hdr       NMHDR
	IItem     int32
	ISubItem  int32
	UNewState uint32
	UOldState uint32
	UChanged  uint32
	PtAction  POINT
	LParam    uintptr
}

type LVCOLUMNW struct {
	Mask       uint32
	Fmt        int32
	Cx         int32
	PszText    *uint16
	CchTextMax int32
	ISubItem   int32
	IImage     int32
	IOrder     int32
	CxMin      int32
	CxDefault  int32
	CxIdeal    int32
}

type LVITEMW struct {
	Mask       uint32
	IItem      int32
	ISubItem   int32
	State      uint32
	StateMask  uint32
	PszText    *uint16
	CchTextMax int32
	IImage     int32
	LParam     uintptr
	IIndent    int32
	IGroupId   int32
	CColumns   uint32
	PuColumns  uintptr
	PiColFmt   uintptr
	IGroup     int32
}

type SYSTEMTIME struct {
	Year, Month, DayOfWeek, Day, Hour, Minute, Second, Milliseconds uint16
}

type MINMAXINFO struct {
	Reserved, MaxSize, MaxPosition, MinTrackSize, MaxTrackSize POINT
}

func u16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func send(h uintptr, msg uint32, w, l uintptr) uintptr {
	r, _, _ := pSendMessageW.Call(h, uintptr(msg), w, l)
	return r
}

func setText(h uintptr, s string) { pSetWindowTextW.Call(h, uintptr(unsafe.Pointer(u16(s)))) }

func getText(h uintptr) string {
	n, _, _ := pGetWindowTextLengthW.Call(h)
	buf := make([]uint16, n+1)
	pGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return syscall.UTF16ToString(buf)
}

func msgBox(owner uintptr, text, title string, flags uintptr) int {
	r, _, _ := pMessageBoxW.Call(owner, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(title))), flags)
	return int(r)
}

func shellOpen(path string) {
	pShellExecuteW.Call(0, uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(u16(path))), 0, 0, SW_SHOWNORMAL)
}

func documentsDir() string {
	buf := make([]uint16, 520)
	r, _, _ := pSHGetFolderPathW.Call(0, CSIDL_PERSONAL, 0, 0, uintptr(unsafe.Pointer(&buf[0])))
	if r != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
