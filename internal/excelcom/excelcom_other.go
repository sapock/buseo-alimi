//go:build !windows

package excelcom

// Excel은 Windows가 아닌 곳에서는 만들 수 없다.
type Excel struct{}

// Open은 Windows가 아니면 언제나 ErrNotWindows다.
func Open() (*Excel, error) { return nil, ErrNotWindows }

// Snapshot은 쓰이지 않는다.
func (*Excel) Snapshot() (Snapshot, error) { return Snapshot{}, ErrNotWindows }

// ReadSheet는 쓰이지 않는다.
func (*Excel) ReadSheet(book, sheet string) ([][]string, error) { return nil, ErrNotWindows }

// Close는 아무것도 하지 않는다.
func (*Excel) Close() {}
