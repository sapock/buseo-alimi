// Package content는 글 본문을 다룬다: 마크다운 → HTML, HTML 소독, 검색용 글자 뽑기,
// 본문 속 이미지 주소 찾기·바꾸기.
//
// 소독 규칙(구현계획 3장): 표 허용, style은 color·background-color·text-align만,
// img src는 /uploads/ 와 http(s)만(data: 금지), 링크는 새 탭(rel=noopener).
package content

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var (
	policy = newPolicy()
	strict = bluemonday.StrictPolicy()
	md     = goldmark.New(
		goldmark.WithExtensions(extension.GFM), // 표·자동 링크·취소선·체크 목록
		goldmark.WithRendererOptions(html.WithHardWraps()),
	)
)

// 색: #abc, #aabbcc, rgb(…)/rgba(…), 영문 색 이름.
var colorRe = regexp.MustCompile(`^(#[0-9a-fA-F]{3,8}|rgba?\(\s*[\d.%\s,/]+\)|[a-zA-Z]{3,20})$`)

func newPolicy() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowStandardURLs()
	p.AllowURLSchemes("http", "https", "mailto")
	p.AllowRelativeURLs(true)
	p.RequireParseableURLs(true)
	p.AddTargetBlankToFullyQualifiedLinks(true)
	p.RequireNoFollowOnFullyQualifiedLinks(false)

	p.AllowElements("p", "br", "hr", "div", "span", "blockquote", "pre", "code",
		"strong", "b", "em", "i", "u", "s", "strike", "del", "ins", "sub", "sup", "mark",
		"h1", "h2", "h3", "h4", "h5", "h6", "ul", "ol", "li")
	p.AllowAttrs("start").Matching(bluemonday.Integer).OnElements("ol")
	p.AllowAttrs("href").OnElements("a")
	p.AllowAttrs("title").OnElements("a", "img")
	// 체크 목록(마크다운 - [ ])
	p.AllowAttrs("type").Matching(regexp.MustCompile(`^checkbox$`)).OnElements("input")
	p.AllowAttrs("checked", "disabled").Matching(regexp.MustCompile(`^(|checked|disabled|true)$`)).OnElements("input")

	p.AllowTables()
	p.AllowAttrs("colspan", "rowspan").Matching(bluemonday.Integer).OnElements("td", "th")
	p.AllowAttrs("colwidth").Matching(regexp.MustCompile(`^[\d,]+$`)).OnElements("td", "th")

	p.AllowAttrs("src").Matching(regexp.MustCompile(`^(/uploads/[A-Za-z0-9._-]+|https?://\S+)$`)).OnElements("img")
	p.AllowAttrs("alt").OnElements("img")
	p.AllowAttrs("width", "height").Matching(bluemonday.Integer).OnElements("img")

	styled := []string{"p", "span", "div", "h1", "h2", "h3", "h4", "h5", "h6", "td", "th", "li", "mark"}
	p.AllowStyles("color", "background-color").MatchingHandler(func(v string) bool {
		return colorRe.MatchString(strings.TrimSpace(v))
	}).OnElements(styled...)
	p.AllowStyles("text-align").MatchingEnum("left", "right", "center", "justify").OnElements(styled...)
	return p
}

// Sanitize는 HTML을 허용 목록으로 소독한다.
func Sanitize(s string) string {
	return strings.TrimSpace(policy.Sanitize(s))
}

// Markdown은 마크다운을 HTML로 바꾼 뒤 소독한다(마크다운 안의 HTML 태그는 지운다).
func Markdown(src string) string {
	var b bytes.Buffer
	if err := md.Convert([]byte(src), &b); err != nil {
		return Sanitize("<pre>" + xhtml.EscapeString(src) + "</pre>")
	}
	return Sanitize(b.String())
}

// MarkdownRaw는 소독하지 않은 렌더 결과다(이미지 주소 찾기용 — 화면에 쓰지 말 것).
func MarkdownRaw(src string) string {
	var b bytes.Buffer
	_ = md.Convert([]byte(src), &b)
	return b.String()
}

var spaces = regexp.MustCompile(`\s+`)

// Text는 검색·요약용으로 글자만 뽑는다.
func Text(h string) string {
	// 블록 사이가 붙지 않게 줄을 띄운다.
	h = blockEnd.ReplaceAllString(h, "$0 ")
	t := xhtml.UnescapeString(strict.Sanitize(h))
	return strings.TrimSpace(spaces.ReplaceAllString(t, " "))
}

var blockEnd = regexp.MustCompile(`(?i)</(p|div|li|td|th|h[1-6]|tr|blockquote|pre)>|<br\s*/?>`)

// ImageSrcs는 본문의 img src를 나온 차례대로(겹치지 않게)돌려준다.
func ImageSrcs(h string) []string {
	var out []string
	seen := map[string]bool{}
	walk(h, func(n *xhtml.Node) {
		if n.DataAtom == atom.Img {
			for _, a := range n.Attr {
				if a.Key == "src" && !seen[a.Val] {
					seen[a.Val] = true
					out = append(out, a.Val)
				}
			}
		}
	})
	return out
}

// ReplaceImageSrcs는 img src를 repl에 따라 바꾼다(없는 것은 그대로).
func ReplaceImageSrcs(h string, repl map[string]string) string {
	if len(repl) == 0 {
		return h
	}
	nodes, err := parse(h)
	if err != nil {
		return h
	}
	var b bytes.Buffer
	for _, n := range nodes {
		visit(n, func(n *xhtml.Node) {
			if n.DataAtom != atom.Img {
				return
			}
			for i, a := range n.Attr {
				if a.Key == "src" {
					if v, ok := repl[a.Val]; ok {
						n.Attr[i].Val = v
					}
				}
			}
		})
		_ = xhtml.Render(&b, n)
	}
	return b.String()
}

// UploadNames는 본문이 쓰는 /uploads/ 이미지 이름이다.
func UploadNames(h string) []string {
	var out []string
	for _, s := range ImageSrcs(h) {
		if name, ok := strings.CutPrefix(s, "/uploads/"); ok && name != "" {
			out = append(out, name)
		}
	}
	return out
}

func parse(h string) ([]*xhtml.Node, error) {
	ctx := &xhtml.Node{Type: xhtml.ElementNode, Data: "div", DataAtom: atom.Div}
	return xhtml.ParseFragment(strings.NewReader(h), ctx)
}

func walk(h string, f func(*xhtml.Node)) {
	nodes, err := parse(h)
	if err != nil {
		return
	}
	for _, n := range nodes {
		visit(n, f)
	}
}

func visit(n *xhtml.Node, f func(*xhtml.Node)) {
	f(n)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		visit(c, f)
	}
}
