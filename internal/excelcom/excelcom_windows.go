//go:build windows

package excelcom

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
)

// go-ole의 SafeArray 구조체는 64비트에서 자료 포인터 크기가 맞지 않아, 배열은 oleaut32를 직접 부른다.
var (
	oleaut32              = windows.NewLazySystemDLL("oleaut32.dll")
	procSafeArrayGetDim   = oleaut32.NewProc("SafeArrayGetDim")
	procSafeArrayGetLB    = oleaut32.NewProc("SafeArrayGetLBound")
	procSafeArrayGetUB    = oleaut32.NewProc("SafeArrayGetUBound")
	procSafeArrayAccess   = oleaut32.NewProc("SafeArrayAccessData")
	procSafeArrayUnaccess = oleaut32.NewProc("SafeArrayUnaccessData")
)

// Excel은 실행 중인 엑셀에 붙은 연결이다. 만든 고루틴에서만 쓰고 Close로 닫는다
// (COM 단일 스레드 아파트라 OS 스레드를 붙잡아 둔다).
type Excel struct {
	app *ole.IDispatch
}

// Open은 이미 실행 중인 엑셀에 붙는다. 엑셀을 새로 띄우지 않는다.
func Open() (*Excel, error) {
	runtime.LockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		// S_FALSE(이미 초기화됨)는 괜찮다.
		var oe *ole.OleError
		if !errors.As(err, &oe) || oe.Code() != 1 {
			runtime.UnlockOSThread()
			return nil, fmt.Errorf("COM 초기화: %w", err)
		}
	}
	fail := func(err error) (*Excel, error) {
		ole.CoUninitialize()
		runtime.UnlockOSThread()
		return nil, err
	}
	clsid, err := ole.CLSIDFromProgID("Excel.Application")
	if err != nil {
		return fail(errors.New("이 PC에 엑셀이 설치돼 있지 않아요"))
	}
	unk, err := ole.GetActiveObject(clsid, ole.IID_IUnknown)
	if err != nil {
		return fail(ErrNoExcel)
	}
	defer unk.Release()
	app, err := unk.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return fail(ErrNoExcel)
	}
	return &Excel{app: app}, nil
}

// Close는 연결을 놓는다(엑셀은 그대로 둔다).
func (x *Excel) Close() {
	if x == nil || x.app == nil {
		return
	}
	x.app.Release()
	x.app = nil
	ole.CoUninitialize()
	runtime.UnlockOSThread()
}

func get(d *ole.IDispatch, name string, args ...any) (*ole.VARIANT, error) {
	v, err := oleutil.GetProperty(d, name, args...)
	if err != nil {
		return nil, fmt.Errorf("엑셀 %s: %w", name, err)
	}
	return v, nil
}

func getObj(d *ole.IDispatch, name string, args ...any) (*ole.IDispatch, error) {
	v, err := get(d, name, args...)
	if err != nil {
		return nil, err
	}
	o := v.ToIDispatch()
	if o == nil {
		v.Clear()
		return nil, fmt.Errorf("엑셀 %s: 없음", name)
	}
	return o, nil // o의 참조는 v가 들고 있다: 다 쓴 뒤 o.Release()
}

func getString(d *ole.IDispatch, name string) string {
	v, err := get(d, name)
	if err != nil {
		return ""
	}
	defer v.Clear()
	return v.ToString()
}

func getInt(d *ole.IDispatch, name string) (int, error) {
	v, err := get(d, name)
	if err != nil {
		return 0, err
	}
	defer v.Clear()
	switch n := v.Value().(type) {
	case int32:
		return int(n), nil
	case int64:
		return int(n), nil
	case float64:
		return int(n), nil
	}
	return 0, fmt.Errorf("엑셀 %s: 숫자가 아님", name)
}

// Snapshot은 열려 있는 통합문서와 시트 이름을 돌려준다.
func (x *Excel) Snapshot() (Snapshot, error) {
	var s Snapshot
	if ab, err := getObj(x.app, "ActiveWorkbook"); err == nil {
		s.ActiveBook = getString(ab, "Name")
		ab.Release()
	}
	books, err := getObj(x.app, "Workbooks")
	if err != nil {
		return s, err
	}
	defer books.Release()
	n, err := getInt(books, "Count")
	if err != nil {
		return s, err
	}
	for i := 1; i <= n; i++ {
		wb, err := getObj(books, "Item", i)
		if err != nil {
			return s, err
		}
		b := Book{Name: getString(wb, "Name")}
		if as, err := getObj(wb, "ActiveSheet"); err == nil {
			b.Active = getString(as, "Name")
			as.Release()
		}
		if sheets, err := getObj(wb, "Worksheets"); err == nil {
			cnt, _ := getInt(sheets, "Count")
			for j := 1; j <= cnt; j++ {
				if ws, err := getObj(sheets, "Item", j); err == nil {
					b.Sheets = append(b.Sheets, getString(ws, "Name"))
					ws.Release()
				}
			}
			sheets.Release()
		}
		wb.Release()
		// 개인용 매크로 통합문서(PERSONAL.XLSB 등)처럼 숨은 것도 보이지만 그대로 둔다.
		s.Books = append(s.Books, b)
	}
	return s, nil
}

// ReadSheet는 book 통합문서의 sheet 시트에서 사용한 범위(UsedRange)의 값을 읽는다.
// 숫자는 1234처럼, 글자는 그대로 돌려준다(엑셀이 보여 주는 서식이 아니라 값).
func (x *Excel) ReadSheet(book, sheet string) ([][]string, error) {
	books, err := getObj(x.app, "Workbooks")
	if err != nil {
		return nil, err
	}
	defer books.Release()
	wb, err := getObj(books, "Item", book)
	if err != nil {
		return nil, fmt.Errorf("엑셀에 %q 문서가 열려 있지 않아요", book)
	}
	defer wb.Release()
	sheets, err := getObj(wb, "Worksheets")
	if err != nil {
		return nil, err
	}
	defer sheets.Release()
	ws, err := getObj(sheets, "Item", sheet)
	if err != nil {
		return nil, fmt.Errorf("%q 문서에 %q 시트가 없어요", book, sheet)
	}
	defer ws.Release()
	used, err := getObj(ws, "UsedRange")
	if err != nil {
		return nil, err
	}
	defer used.Release()

	rowsObj, err := getObj(used, "Rows")
	if err != nil {
		return nil, err
	}
	nRows, err := getInt(rowsObj, "Count")
	rowsObj.Release()
	if err != nil {
		return nil, err
	}
	colsObj, err := getObj(used, "Columns")
	if err != nil {
		return nil, err
	}
	nCols, err := getInt(colsObj, "Count")
	colsObj.Release()
	if err != nil {
		return nil, err
	}
	rng := used
	if nRows > MaxRows || nCols > MaxCols {
		r, err := getObj(used, "Resize", min(nRows, MaxRows), min(nCols, MaxCols))
		if err != nil {
			return nil, err
		}
		defer r.Release()
		rng = r
	}

	v, err := get(rng, "Value2")
	if err != nil {
		return nil, err
	}
	defer v.Clear()
	if v.VT&ole.VT_ARRAY == 0 {
		return [][]string{{cellText(v)}}, nil // 칸 하나
	}
	return readGrid(uintptr(v.Val))
}

// readGrid는 엑셀 Value2의 2차원 배열(첫 차원 = 행, 둘째 = 열, 메모리는 열 우선)을 읽는다.
// merge-master(excel-com)와 같은 방식이다.
func readGrid(psa uintptr) ([][]string, error) {
	if psa == 0 {
		return nil, errors.New("엑셀 값이 비어 있어요")
	}
	if dims, _, _ := procSafeArrayGetDim.Call(psa); dims != 2 {
		return nil, fmt.Errorf("엑셀 값이 2차원 배열이 아니에요(%d차원)", dims)
	}
	bound := func(proc *windows.LazyProc, dim uintptr) (int32, error) {
		var b int32
		if hr, _, _ := proc.Call(psa, dim, uintptr(unsafe.Pointer(&b))); hr != 0 {
			return 0, fmt.Errorf("배열 크기 읽기: 0x%x", hr)
		}
		return b, nil
	}
	var lb, ub [2]int32
	for d := range 2 {
		var err error
		if lb[d], err = bound(procSafeArrayGetLB, uintptr(d+1)); err != nil {
			return nil, err
		}
		if ub[d], err = bound(procSafeArrayGetUB, uintptr(d+1)); err != nil {
			return nil, err
		}
	}
	rows, cols := int(ub[0]-lb[0]+1), int(ub[1]-lb[1]+1)
	if rows <= 0 || cols <= 0 {
		return nil, nil
	}

	var data unsafe.Pointer
	if hr, _, _ := procSafeArrayAccess.Call(psa, uintptr(unsafe.Pointer(&data))); hr != 0 {
		return nil, fmt.Errorf("배열 잠그기: 0x%x", hr)
	}
	defer procSafeArrayUnaccess.Call(psa)

	cells := unsafe.Slice((*ole.VARIANT)(data), rows*cols)
	out := make([][]string, rows)
	for r := range rows {
		out[r] = make([]string, cols)
		for c := range cols {
			out[r][c] = cellText(&cells[c*rows+r])
		}
	}
	return out, nil
}

// cellText는 칸 값 하나를 글자로 바꾼다. 오류 칸(#N/A 등)은 빈 칸으로 본다.
func cellText(v *ole.VARIANT) string {
	switch v.VT {
	case ole.VT_EMPTY, ole.VT_NULL, ole.VT_ERROR:
		return ""
	case ole.VT_BSTR:
		return v.ToString()
	case ole.VT_R8, ole.VT_DATE:
		return FormatNumber(*(*float64)(unsafe.Pointer(&v.Val)))
	case ole.VT_BOOL:
		if v.Val != 0 {
			return "TRUE"
		}
		return "FALSE"
	}
	if x := v.Value(); x != nil {
		return fmt.Sprint(x)
	}
	return ""
}
