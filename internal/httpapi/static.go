package httpapi

import (
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

// noWebPage는 화면을 빌드하지 않은 개발 빌드에서 보여 준다.
const noWebPage = `<!doctype html>
<html lang="ko"><head><meta charset="utf-8"><title>부서 알리미</title></head>
<body style="font-family:sans-serif;padding:2rem">
<h1>부서 알리미</h1>
<p>서버는 돌고 있지만 웹 화면이 이 실행 파일에 들어 있지 않아요.</p>
<p>개발 중이면 <code>scripts/build.sh</code>로 화면까지 함께 빌드하거나, <code>web/</code>에서 <code>pnpm dev</code>로 띄우세요.</p>
<p><a href="/api/health">/api/health</a></p>
</body></html>`

// spaHandler는 빌드된 화면 파일을 내보낸다. 없는 경로는 index.html로 돌려 화면 라우터가 처리하게 한다.
//   - /assets/* : 이름에 해시가 들어 있어 오래 캐시
//   - index.html : 늘 새로 받게(no-cache) — 업데이트하면 바로 새 화면
func spaHandler(web fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}

		if web != nil && name != "index.html" {
			if serveFile(w, r, web, name) {
				return
			}
			// 확장자가 있는 경로(예: /favicon.ico, /assets/x.js)가 없으면 index.html 대신 404.
			if path.Ext(name) != "" {
				http.NotFound(w, r)
				return
			}
		}

		if web == nil || !serveFile(w, r, web, "index.html") {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			w.WriteHeader(http.StatusServiceUnavailable)
			io.WriteString(w, noWebPage)
		}
	})
}

// serveFile은 web에서 name을 찾아 내보낸다. 파일이 없거나 폴더면 false.
func serveFile(w http.ResponseWriter, r *http.Request, web fs.FS, name string) bool {
	f, err := web.Open(name)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			http.Error(w, "file error", http.StatusInternalServerError)
			return true
		}
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		return false
	}

	if ct := mime.TypeByExtension(path.Ext(name)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	rs, ok := f.(io.ReadSeeker)
	if !ok {
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			io.Copy(w, f)
		}
		return true
	}
	http.ServeContent(w, r, name, st.ModTime(), rs)
	return true
}
