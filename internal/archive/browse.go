package archive

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Folder는 폴더 찾아보기의 한 줄이다.
type Folder struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// Listing은 폴더 하나의 하위 폴더 목록이다.
type Listing struct {
	Path   string   `json:"path"`   // ""이면 맨 위(드라이브 목록)
	Parent string   `json:"parent"` // 위 폴더(맨 위면 "")
	Dirs   []Folder `json:"dirs"`
	Roots  []Folder `json:"roots"`
	Error  string   `json:"error,omitempty"`
}

// MaxListing은 한 번에 보여 줄 하위 폴더 수다.
const MaxListing = 500

// Roots는 맨 위 목록이다(Windows는 드라이브, 그 밖은 /).
func Roots() []Folder {
	if runtime.GOOS != "windows" {
		return []Folder{{Name: "/", Path: "/"}}
	}
	var out []Folder
	for c := 'A'; c <= 'Z'; c++ {
		p := string(c) + `:\`
		if _, err := os.Stat(p); err == nil {
			out = append(out, Folder{Name: string(c) + ":", Path: p})
		}
	}
	return out
}

// Browse는 path의 하위 폴더를 이름 순으로 돌려준다(숨김·시스템 폴더 제외).
// 이 서버(서비스 계정)가 볼 수 있는 것만 보이므로, 보이는 폴더는 서비스도 쓸 수 있을 가능성이 높다.
func Browse(path string) Listing {
	l := Listing{Roots: Roots(), Dirs: []Folder{}}
	path = strings.TrimSpace(path)
	if path == "" {
		l.Dirs = l.Roots
		return l
	}
	if !filepath.IsAbs(path) {
		l.Error = "전체 경로가 아니에요"
		return l
	}
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" && len(path) == 2 && path[1] == ':' {
		path += `\`
	}
	l.Path = path
	if parent := filepath.Dir(path); parent != path {
		l.Parent = parent
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		l.Error = "폴더를 열 수 없어요: " + reason(err)
		return l
	}
	for _, e := range entries {
		n := e.Name()
		if !e.IsDir() || strings.HasPrefix(n, ".") || strings.HasPrefix(n, "$") ||
			strings.EqualFold(n, "System Volume Information") {
			continue
		}
		l.Dirs = append(l.Dirs, Folder{Name: n, Path: filepath.Join(path, n)})
	}
	sort.Slice(l.Dirs, func(i, j int) bool { return strings.ToLower(l.Dirs[i].Name) < strings.ToLower(l.Dirs[j].Name) })
	if len(l.Dirs) > MaxListing {
		l.Dirs = l.Dirs[:MaxListing]
	}
	return l
}

// Mkdir는 parent 아래에 새 폴더를 만든다.
func Mkdir(parent, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `<>:"/\|?*`) {
		return "", invalid(`폴더 이름에 쓸 수 없는 글자가 있어요 (< > : " / \ | ? *)`)
	}
	if !filepath.IsAbs(parent) {
		return "", invalid("위 폴더를 먼저 골라 주세요")
	}
	p := filepath.Join(parent, name)
	if err := os.Mkdir(p, 0o755); err != nil && !os.IsExist(err) {
		return "", invalid("폴더를 만들 수 없어요: %s", reason(err))
	}
	return p, nil
}
