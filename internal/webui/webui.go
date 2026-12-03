// Package webui는 React 빌드 결과(web/ → internal/webui/dist/app)를 실행 파일에 넣는다.
//
// 프론트를 빌드하지 않고 Go만 빌드해도 컴파일되도록 dist/.keep을 함께 넣고,
// 화면이 없으면 Available()이 false를 돌려준다.
package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// FS는 빌드된 화면 파일(index.html, assets/...)이다. 화면이 없으면 빈 폴더다.
func FS() fs.FS {
	sub, err := fs.Sub(dist, "dist/app")
	if err != nil {
		panic(err) // 상수 경로라 일어나지 않는다.
	}
	return sub
}

// Available은 화면이 빌드되어 들어 있는지 알려 준다.
func Available() bool {
	_, err := fs.Stat(FS(), "index.html")
	return err == nil
}
