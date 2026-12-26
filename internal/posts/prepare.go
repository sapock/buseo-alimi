package posts

import (
	"context"
	"strings"

	"github.com/sapock/buseo-alimi/internal/content"
	"github.com/sapock/buseo-alimi/internal/uploads"
)

// MaxFetch는 저장 한 번에 바깥에서 가져오는 이미지 수다.
const MaxFetch = 30

// FailedImage는 가져오지 못한 이미지다(화면에서 ⚠ 표시 + '따로 복사해 붙여 주세요').
type FailedImage struct {
	Src    string `json:"src"`
	Reason string `json:"reason"`
}

// Prepare는 본문을 저장할 모양으로 만든다.
//   - 마크다운은 HTML로 바꾼다.
//   - data: 이미지는 업로드로 바꾸고, 바깥 http(s) 이미지는 서버가 받아 업로드로 바꾼다(받을 수 있으면).
//   - cid:·file:·blob: 처럼 서버가 읽을 수 없는 이미지는 실패로 알린다(소독하면서 빠진다).
//   - 소독하고 검색용 글자를 뽑는다.
//
// selfHosts는 이 서버의 주소(예: 10.1.2.3:8070) — 그 주소의 /uploads/ 는 상대 주소로 바꾼다.
func Prepare(ctx context.Context, format, source string, up *uploads.Store, by string, selfHosts []string) (Body, []FailedImage) {
	failed := []FailedImage{}
	repl := map[string]string{}
	fetched := 0
	for _, src := range content.ImageSrcs(asHTML(format, source)) {
		switch {
		case strings.HasPrefix(src, "/uploads/"):
		case strings.HasPrefix(src, "data:image/"):
			if u, err := up.SaveDataURL(ctx, src, by); err == nil {
				repl[src] = u.URL
			} else {
				failed = append(failed, FailedImage{Src: shorten(src), Reason: err.Error()})
			}
		case strings.HasPrefix(src, "http://"), strings.HasPrefix(src, "https://"):
			if local, ok := selfUpload(src, selfHosts); ok {
				repl[src] = local
				continue
			}
			if fetched >= MaxFetch {
				failed = append(failed, FailedImage{Src: src, Reason: "이미지가 너무 많아 가져오지 않았어요"})
				continue
			}
			fetched++
			if u, err := up.Fetch(ctx, src, by); err == nil {
				repl[src] = u.URL
			} else {
				failed = append(failed, FailedImage{Src: src, Reason: err.Error()})
			}
		default:
			failed = append(failed, FailedImage{Src: shorten(src), Reason: "메일 안에만 있는 이미지라 읽을 수 없어요"})
		}
	}

	var b Body
	if format == FormatMD {
		b.Source = source
		for from, to := range repl {
			b.Source = strings.ReplaceAll(b.Source, from, to)
		}
		b.HTML = content.Markdown(b.Source)
	} else {
		b.HTML = content.Sanitize(content.ReplaceImageSrcs(source, repl))
		b.Source = b.HTML
	}
	b.Text = content.Text(b.HTML)
	b.Uploads = content.UploadNames(b.HTML)
	return b, failed
}

// asHTML은 이미지 주소를 찾으려고 HTML로 본다(마크다운은 소독 전 렌더).
func asHTML(format, source string) string {
	if format == FormatMD {
		return content.MarkdownRaw(source)
	}
	return source
}

func selfUpload(src string, hosts []string) (string, bool) {
	for _, h := range hosts {
		for _, scheme := range []string{"http://", "https://"} {
			if rest, ok := strings.CutPrefix(src, scheme+h+"/uploads/"); ok && uploads.ValidName(rest) {
				return "/uploads/" + rest, true
			}
		}
	}
	return "", false
}

func shorten(s string) string {
	if len(s) > 80 {
		return s[:80] + "…"
	}
	return s
}
