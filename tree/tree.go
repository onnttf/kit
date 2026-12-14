package tree

import (
	"errors"
	"fmt"
	"slices"
)

var (
	ErrInvalidInput  = errors.New("tree: invalid input")
	ErrKeyNotSet     = errors.New("tree: key function is required")
	ErrDuplicateKey  = errors.New("tree: duplicate key")
	ErrMissingParent = errors.New("tree: missing parent")
	ErrCycle         = errors.New("tree: cycle")
	ErrKeyNotFound   = errors.New("tree: key not found")
)

type Node[T any, K comparable] struct {
	Key      K
	Parent   *K
	Value    T
	Children []Node[T, K]
	Depth    int
}

type Tree[T any, K comparable] struct {
	roots []Node[T, K]
	index map[K]*Node[T, K]
}

func (t *Tree[T, K]) Get(key K) (Node[T, K], bool) {
	if t == nil {
		return Node[T, K]{}, false
	}
	n, ok := t.index[key]
	if !ok {
		return Node[T, K]{}, false
	}
	return n.clone(), true
}

func (t *Tree[T, K]) Roots() []Node[T, K] {
	if t == nil {
		return nil
	}
	return cloneNodes(t.roots)
}

func (t *Tree[T, K]) Children(key K) ([]Node[T, K], bool) {
	if t == nil {
		return nil, false
	}
	n, ok := t.index[key]
	if !ok {
		return nil, false
	}
	return cloneNodes(n.Children), true
}

func (t *Tree[T, K]) Walk(fn func(node Node[T, K], parent *Node[T, K]) bool) (bool, error) {
	if fn == nil {
		return false, fmt.Errorf("%w: walk function is nil", ErrInvalidInput)
	}
	if t == nil {
		return true, nil
	}
	var walk func([]Node[T, K], *Node[T, K]) bool
	walk = func(nodes []Node[T, K], parent *Node[T, K]) bool {
		for i := range nodes {
			current := &nodes[i]
			var parentCopy *Node[T, K]
			if parent != nil {
				parentCopy = new(parent.clone())
			}
			if !fn(current.clone(), parentCopy) || !walk(current.Children, current) {
				return false
			}
		}
		return true
	}
	return walk(t.roots, nil), nil
}

func (n *Node[T, K]) clone() Node[T, K] {
	var parent *K
	if n.Parent != nil {
		parent = new(*n.Parent)
	}
	return Node[T, K]{
		Key:      n.Key,
		Value:    n.Value,
		Depth:    n.Depth,
		Parent:   parent,
		Children: cloneNodes(n.Children),
	}
}

func cloneNodes[T any, K comparable](nodes []Node[T, K]) []Node[T, K] {
	if len(nodes) == 0 {
		return []Node[T, K]{}
	}
	size := cap(nodes)
	buf := slices.Clone(nodes[:size])
	parents := make([]K, size)
	var link func(int) []Node[T, K]
	link = func(count int) []Node[T, K] {
		dst := buf[:count:count]
		buf = buf[count:]
		for i := range dst {
			n := &dst[i]
			if n.Parent != nil {
				parents[0] = *n.Parent
				n.Parent = &parents[0]
				parents = parents[1:]
			}
			if len(n.Children) > 0 {
				n.Children = link(len(n.Children))
			}
		}
		return dst
	}
	return link(len(nodes))
}
