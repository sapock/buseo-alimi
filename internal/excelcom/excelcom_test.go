package excelcom

import "testing"

func TestToTSV(t *testing.T) {
	got := ToTSV([][]string{
		{"이름", "ID", "IP", ""},
		{"홍길동", "hong", "10.0.0.1"},
		{"줄\n바꿈", `따"옴`, "탭\t"},
		{"", "", ""},
		{" ", ""},
	})
	want := "이름\tID\tIP\r\n홍길동\thong\t10.0.0.1\r\n\"줄\n바꿈\"\t\"따\"\"옴\"\t\"탭\t\"\r\n"
	if got != want {
		t.Errorf("ToTSV = %q\nwant %q", got, want)
	}
	if ToTSV(nil) != "" {
		t.Error("빈 표")
	}
}

func TestFormatNumber(t *testing.T) {
	for f, want := range map[float64]string{1234: "1234", 1.5: "1.5", 20230001: "20230001", 0: "0", -3: "-3"} {
		if got := FormatNumber(f); got != want {
			t.Errorf("FormatNumber(%v) = %q, want %q", f, got, want)
		}
	}
}
