package search

import (
	"errors"
	"fmt"
	"strings"
)

const (
	colon = ':'
	slash = '/'
)

var (
	// errDupItem means adding duplicated item.
	errDupItem = errors.New("duplicated item")
	// errDupSlash means item is started with more than one slash.
	errDupSlash = errors.New("duplicated slash")
	// errEmptyItem means adding empty item.
	errEmptyItem = errors.New("empty item")
	// errInvalidState means search tree is in an invalid state.
	errInvalidState = errors.New("search tree is in an invalid state")
	// errNotFromRoot means path is not starting with slash.
	errNotFromRoot = errors.New("path should start with /")

	// NotFound is used to hold the not found result.
	NotFound Result
)

type (
	node struct {
		item     any
		route    string // the route that item was added with
		children [2]map[string]*node
	}

	// A Tree is a search tree.
	Tree struct {
		root *node
	}

	// A Result is a search result from tree.
	Result struct {
		Item   any
		Params map[string]string
	}
)

// NewTree returns a Tree.
func NewTree() *Tree {
	return &Tree{
		root: newNode(nil),
	}
}

// Add adds item to associate with route.
func (t *Tree) Add(route string, item any) error {
	if len(route) == 0 || route[0] != slash {
		return errNotFromRoot
	}

	if item == nil {
		return errEmptyItem
	}

	err := add(t.root, route[1:], route, item)
	switch {
	case errors.Is(err, errDupItem):
		return duplicatedItem(route)
	case errors.Is(err, errDupSlash):
		return duplicatedSlash(route)
	default:
		return err
	}
}

// Search searches item that associates with given route.
// If more than one route matches, static segments take precedence over params, from left to right.
func (t *Tree) Search(route string) (Result, bool) {
	if len(route) == 0 || route[0] != slash {
		return NotFound, false
	}

	var result Result
	nd := t.next(t.root, route[1:], &result)
	if nd == nil {
		return NotFound, false
	}

	result.Item = nd.item
	return result, true
}

// next returns the node that matches route and collects the params into result.
func (t *Tree) next(n *node, route string, result *Result) *node {
	if len(route) == 0 && n.item != nil {
		return n
	}

	for i := range route {
		if route[i] != slash {
			continue
		}

		token := route[:i]
		rest := route[i+1:]
		if child, ok := n.children[0][token]; ok {
			if found := t.next(child, rest, result); found != nil {
				return found
			}
		}

		if len(n.children[1]) > 1 {
			return t.nextParams(n, token, rest, result)
		}

		for k, v := range n.children[1] {
			if found := t.next(v, rest, result); found != nil {
				addParam(result, k[1:], token)
				return found
			}
		}

		return nil
	}

	if child, ok := n.children[0][route]; ok && child.item != nil {
		return child
	}

	var name string
	var found *node
	for k, v := range n.children[1] {
		// always choose the same one if the routes only differ in the param name
		if v.item != nil && (found == nil || k < name) {
			name, found = k, v
		}
	}
	if found != nil {
		addParam(result, name[1:], route)
	}

	return found
}

// nextParams is used when n has params with different names, like /:id/a and /:name/:b.
// More than one of them can match, choose by precedence, not by the random order of the map.
func (t *Tree) nextParams(n *node, token, rest string, result *Result) *node {
	var name string
	var best Result
	var found *node

	for k, v := range n.children[1] {
		nd := t.next(v, rest, result)
		if nd == nil {
			continue
		}

		if found == nil || precedes(nd.route, found.route) {
			name, best, found = k, *result, nd
		}
		*result = Result{}
	}

	if found != nil {
		*result = best
		addParam(result, name[1:], token)
	}

	return found
}

func (nd *node) getChildren(route string) map[string]*node {
	if isParam(route) {
		return nd.children[1]
	}

	return nd.children[0]
}

func add(nd *node, path, route string, item any) error {
	if len(path) == 0 {
		if nd.item != nil {
			return errDupItem
		}

		nd.item = item
		nd.route = route
		return nil
	}

	if path[0] == slash {
		return errDupSlash
	}

	for i := range path {
		if path[i] != slash {
			continue
		}

		token := path[:i]
		children := nd.getChildren(token)
		if child, ok := children[token]; ok {
			if child == nil {
				return errInvalidState
			}

			return add(child, path[i+1:], route, item)
		}

		child := newNode(nil)
		children[token] = child
		return add(child, path[i+1:], route, item)
	}

	children := nd.getChildren(path)
	if child, ok := children[path]; ok {
		if child.item != nil {
			return errDupItem
		}

		child.item = item
		child.route = route
	} else {
		child = newNode(item)
		child.route = route
		children[path] = child
	}

	return nil
}

func addParam(result *Result, k, v string) {
	if result.Params == nil {
		result.Params = make(map[string]string)
	}

	result.Params[k] = v
}

func duplicatedItem(item string) error {
	return fmt.Errorf("duplicated item for %s", item)
}

func duplicatedSlash(item string) error {
	return fmt.Errorf("duplicated slash for %s", item)
}

func isParam(token string) bool {
	return len(token) > 0 && token[0] == colon
}

func newNode(item any) *node {
	return &node{
		item: item,
		children: [2]map[string]*node{
			make(map[string]*node),
			make(map[string]*node),
		},
	}
}

// precedes returns true if route a takes precedence over route b, both of them match the same path.
func precedes(a, b string) bool {
	restA, restB := a, b
	for more := true; more; {
		var tokenA, tokenB string
		tokenA, restA, more = strings.Cut(restA, "/")
		tokenB, restB, _ = strings.Cut(restB, "/")
		if isParam(tokenA) != isParam(tokenB) {
			return isParam(tokenB)
		}
	}

	// always choose the same one if the routes only differ in the param names
	return a < b
}
