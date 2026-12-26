package content

import (
	"strings"
	"testing"
)

func TestSanitize(t *testing.T) {
	cases := []struct{ in, want, not string }{
		{`<p onclick="x()">hi<script>alert(1)</script></p>`, `<p>hi</p>`, "script"},
		{`<span style="color: #ff0000; font-size: 20px; margin: 3px">빨강</span>`, `<span style="color: #ff0000">빨강</span>`, "font-size"},
		{`<p style="text-align: center">가운데</p>`, `<p style="text-align: center">가운데</p>`, ""},
		{`<td style="background-color: rgb(255, 255, 0)" colspan="2">칸</td>`, `background-color: rgb(255, 255, 0)`, ""},
		{`<span style="color: expression(alert(1))">x</span>`, `<span>x</span>`, "expression"},
		{`<img src="data:image/png;base64,AAAA">`, ``, "data:"},
		{`<img src="/uploads/abc.png" alt="그림">`, `<img src="/uploads/abc.png" alt="그림">`, ""},
		{`<img src="https://kor3.example.com/a.png">`, `src="https://kor3.example.com/a.png"`, ""},
		{`<img src="cid:image001.png@01D">`, ``, "cid:"},
		{`<a href="https://example.com">링크</a>`, `target="_blank"`, ""},
		{`<a href="javascript:alert(1)">x</a>`, ``, "javascript"},
		{`<iframe src="https://x"></iframe>`, ``, "iframe"},
		{`<table><tbody><tr><th>머리</th></tr><tr><td>칸</td></tr></tbody></table>`, `<table><tbody><tr><th>머리</th></tr><tr><td>칸</td></tr></tbody></table>`, ""},
	}
	for _, c := range cases {
		got := Sanitize(c.in)
		if c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("Sanitize(%q) = %q, want contains %q", c.in, got, c.want)
		}
		if c.not != "" && strings.Contains(got, c.not) {
			t.Errorf("Sanitize(%q) = %q, must not contain %q", c.in, got, c.not)
		}
	}
	if got := Sanitize(`<a href="https://example.com">x</a>`); !strings.Contains(got, "noopener") {
		t.Errorf("새 탭 링크에 noopener가 없다: %s", got)
	}
}

func TestMarkdown(t *testing.T) {
	got := Markdown("# 제목\n\n**굵게** https://example.com\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n<script>x</script>")
	for _, want := range []string{"<h1", "<strong>굵게</strong>", `href="https://example.com"`, "<table>", "<td>1</td>"} {
		if !strings.Contains(got, want) {
			t.Errorf("Markdown에 %q가 없다: %s", want, got)
		}
	}
	if strings.Contains(got, "script") {
		t.Errorf("script가 남았다: %s", got)
	}
}

func TestTextAndImages(t *testing.T) {
	h := `<p>안녕&amp;하세요</p><p>둘째<img src="/uploads/a.png"><img src="https://x/b.png"></p><table><tr><td>칸1</td><td>칸2</td></tr></table><img src="/uploads/a.png">`
	if got := Text(h); got != "안녕&하세요 둘째 칸1 칸2" {
		t.Errorf("Text = %q", got)
	}
	if got := strings.Join(ImageSrcs(h), ","); got != "/uploads/a.png,https://x/b.png" {
		t.Errorf("ImageSrcs = %q", got)
	}
	if got := strings.Join(UploadNames(h), ","); got != "a.png" {
		t.Errorf("UploadNames = %q", got)
	}
	r := ReplaceImageSrcs(h, map[string]string{"https://x/b.png": "/uploads/b.png"})
	if !strings.Contains(r, `src="/uploads/b.png"`) || strings.Contains(r, "https://x/b.png") || !strings.Contains(r, "<td>칸1</td>") {
		t.Errorf("ReplaceImageSrcs = %s", r)
	}
}
