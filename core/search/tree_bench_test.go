package search

import (
	"fmt"
	"strings"
	"testing"
)

func BenchmarkTreeSearch(b *testing.B) {
	// An empty expected route denotes a miss.
	bench := func(name, path, want string, routes ...string) {
		b.Run(name, func(b *testing.B) {
			tree := NewTree()
			for _, route := range routes {
				if err := tree.Add(route, route); err != nil {
					b.Fatal(err)
				}
			}

			if got, ok := tree.Search(path); ok != (want != "") || (ok && got.Item != want) {
				b.Fatalf("Search(%q) = (%v, %t), want route %q", path, got.Item, ok, want)
			}

			b.ReportAllocs()
			for b.Loop() {
				tree.Search(path)
			}
		})
	}

	bench("Root", "/", "/", "/")
	bench("EmptyPath", "", "", "/")
	bench("MissingSlash", "abc", "", "/:id")
	bench("EmptyTree", "/abc", "")
	bench("SingleStatic", "/abc", "/abc", "/abc")
	bench("Named/One", "/abc", "/:id", "/:id")
	bench("Named/Four", "/a/b/c/d", "/:a/:b/:c/:d", "/:a/:b/:c/:d")
	bench("Named/ShortPath", "/abc", "", "/:a/:b")
	bench("Mixed", "/users/123/posts/456", "/users/:u/posts/:p", "/users/:u/posts/:p")
	bench("Fallback", "/users/me/edit", "/users/:id/edit", "/users/me/show", "/users/:id/edit")
	bench("MixedMiss", "/users/me/x", "", "/users/me/show", "/users/:id/edit")

	// Distinct suffixes ensure that only one named branch can match.
	named := make([]string, 32)
	for i := range named {
		named[i] = fmt.Sprintf("/:id%d/end%d", i, i)
	}
	bench("Named32/Hit", "/abc/end3", named[3], named...)
	bench("Named32/Miss", "/abc/xyz", "", named...)
	bench("Named32/ShortPath", "/abc", "", named...)

	for _, size := range []int{20, 602} {
		routes := make([]string, size)
		for i := range routes {
			routes[i] = fmt.Sprintf("/api/item%d/detail", i)
		}
		const fallback = "/api/:id/edit"
		routes = append(routes, fallback)
		prefix := fmt.Sprintf("Static%d/", size)
		path := fmt.Sprintf("/api/item%d/", size/2)
		bench(prefix+"Hit", path+"detail", routes[size/2], routes...)
		bench(prefix+"Fallback", path+"edit", fallback, routes...)
		bench(prefix+"Miss", path+"missing", "", routes...)
		bench(prefix+"LongMiss", "/api/"+strings.Repeat("x", 4096), "", routes...)
	}
}
