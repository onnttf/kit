package tree

import (
	"cmp"
	"fmt"
	"slices"
)

type Builder[T any, K comparable] struct {
	items      []builderItem[T, K]
	keyFunc    func(T) K
	parentFunc func(T) (K, bool)
	compare    func(a, b T) int
	ops        []operation[T, K]
}

type builderItem[T any, K comparable] struct {
	value      T
	parent     K
	hasParent  bool
	insert     int
	hasDeleted bool
}

type operation[T any, K comparable] func(*builderState[T, K]) error

type builderState[T any, K comparable] struct {
	items []builderItem[T, K]
	key   func(T) K
}

func NewBuilder[T any, K comparable]() *Builder[T, K] {
	return &Builder[T, K]{}
}

func (b *Builder[T, K]) KeyBy(key func(T) K) *Builder[T, K] {
	b.keyFunc = key
	return b
}

func (b *Builder[T, K]) ParentBy(parent func(T) (K, bool)) *Builder[T, K] {
	b.parentFunc = parent
	return b
}

func (b *Builder[T, K]) SortFunc(compare func(a, b T) int) *Builder[T, K] {
	b.compare = compare
	return b
}

func (b *Builder[T, K]) Add(items ...T) *Builder[T, K] {
	for _, v := range items {
		b.items = append(b.items, builderItem[T, K]{value: v, insert: len(b.items)})
	}
	return b
}

func (b *Builder[T, K]) Update(key K, fn func(*T)) *Builder[T, K] {
	b.ops = append(b.ops, updateOperation(key, fn))
	return b
}

func (b *Builder[T, K]) Remove(key K) *Builder[T, K] {
	b.ops = append(b.ops, removeOperation[T](key))
	return b
}

func (b *Builder[T, K]) Move(key, parent K) *Builder[T, K] {
	b.ops = append(b.ops, moveOperation[T](key, parent))
	return b
}

func (b *Builder[T, K]) Validate() []error {
	if b.keyFunc == nil {
		return []error{ErrKeyNotSet}
	}
	state := b.state()
	var errs []error
	for _, op := range b.ops {
		if err := op(&state); err != nil {
			errs = append(errs, err)
		}
	}
	_, buildErrs := buildTree(state.items, b.keyFunc, b.compare)
	return append(errs, buildErrs...)
}

func (b *Builder[T, K]) Clone() *Builder[T, K] {
	return &Builder[T, K]{
		items:      slices.Clone(b.items),
		keyFunc:    b.keyFunc,
		parentFunc: b.parentFunc,
		compare:    b.compare,
		ops:        slices.Clone(b.ops),
	}
}

func (b *Builder[T, K]) Build() (*Tree[T, K], error) {
	if b.keyFunc == nil {
		return nil, ErrKeyNotSet
	}
	state := b.state()
	for _, op := range b.ops {
		if err := op(&state); err != nil {
			return nil, err
		}
	}
	tree, errs := buildTree(state.items, b.keyFunc, b.compare)
	if len(errs) > 0 {
		return nil, errs[0]
	}
	return tree, nil
}

func (b *Builder[T, K]) state() builderState[T, K] {
	items := slices.Clone(b.items)
	for i := range items {
		if items[i].hasParent || b.parentFunc == nil {
			continue
		}
		parent, ok := b.parentFunc(items[i].value)
		items[i].parent = parent
		items[i].hasParent = ok
	}
	return builderState[T, K]{items: items, key: b.keyFunc}
}

func updateOperation[T any, K comparable](key K, fn func(*T)) operation[T, K] {
	return func(state *builderState[T, K]) error {
		if fn == nil {
			return fmt.Errorf("%w: update function is nil", ErrInvalidInput)
		}
		idx := state.index(key)
		if idx < 0 {
			return fmt.Errorf("%w: key=%v", ErrKeyNotFound, key)
		}
		fn(&state.items[idx].value)
		return nil
	}
}

func removeOperation[T any, K comparable](key K) operation[T, K] {
	return func(state *builderState[T, K]) error {
		if state.index(key) < 0 {
			return fmt.Errorf("%w: key=%v", ErrKeyNotFound, key)
		}

		children := state.childIndex()
		toRemove := make(map[K]struct{})
		stack := slices.Clone(children[key])
		for len(stack) > 0 {
			k := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if _, ok := toRemove[k]; ok {
				continue
			}
			toRemove[k] = struct{}{}
			stack = append(stack, children[k]...)
		}
		toRemove[key] = struct{}{}
		for i := range state.items {
			if _, ok := toRemove[state.key(state.items[i].value)]; ok {
				state.items[i].hasDeleted = true
			}
		}
		return nil
	}
}

func moveOperation[T any, K comparable](key, parent K) operation[T, K] {
	return func(state *builderState[T, K]) error {
		idx := state.index(key)
		if idx < 0 {
			return fmt.Errorf("%w: key=%v", ErrKeyNotFound, key)
		}
		if key == parent {
			return fmt.Errorf("%w: key=%v parent=%v", ErrCycle, key, parent)
		}
		if state.index(parent) < 0 {
			return fmt.Errorf("%w: key=%v parent=%v", ErrMissingParent, key, parent)
		}
		state.items[idx].parent = parent
		state.items[idx].hasParent = true
		return nil
	}
}

func (s *builderState[T, K]) index(key K) int {
	for i, item := range s.items {
		if item.hasDeleted {
			continue
		}
		if s.key(item.value) == key {
			return i
		}
	}
	return -1
}

func (s *builderState[T, K]) childIndex() map[K][]K {
	out := make(map[K][]K)
	for _, item := range s.items {
		if item.hasDeleted || !item.hasParent {
			continue
		}
		out[item.parent] = append(out[item.parent], s.key(item.value))
	}
	return out
}

func buildTree[T any, K comparable](
	items []builderItem[T, K],
	keyOf func(T) K,
	compare func(a, b T) int,
) (*Tree[T, K], []error) {
	nodes := make(map[K]Node[T, K], len(items))
	order := make(map[K]int, len(items))
	parentBy := make(map[K]K, len(items))
	childrenBy := make(map[K][]K, len(items))
	var parentKeys []K
	var live []builderItem[T, K]
	var errs []error

	for _, item := range items {
		if item.hasDeleted {
			continue
		}
		key := keyOf(item.value)
		if _, ok := nodes[key]; ok {
			errs = append(errs, fmt.Errorf("%w: key=%v", ErrDuplicateKey, key))
			continue
		}

		var parent *K
		if item.hasParent {
			value := item.parent
			parent = &value
		}
		nodes[key] = Node[T, K]{
			Key:    key,
			Parent: parent,
			Value:  item.value,
		}
		order[key] = item.insert
		live = append(live, item)

		if item.hasParent {
			parentKeys = append(parentKeys, key)
			parentBy[key] = item.parent
			childrenBy[item.parent] = append(childrenBy[item.parent], key)
		}
	}

	for _, key := range parentKeys {
		parent := parentBy[key]
		if _, ok := nodes[parent]; !ok {
			errs = append(errs, fmt.Errorf("%w: key=%v parent=%v", ErrMissingParent, key, parent))
		}
	}
	for _, key := range detectCycles(parentKeys, parentBy) {
		errs = append(errs, fmt.Errorf("%w: key=%v parent=%v", ErrCycle, key, parentBy[key]))
	}
	if len(errs) > 0 {
		return nil, errs
	}

	var buildNode func(K) Node[T, K]
	buildNode = func(key K) Node[T, K] {
		node := nodes[key]
		for _, childKey := range childrenBy[key] {
			node.Children = append(node.Children, buildNode(childKey))
		}
		return node
	}

	var roots []Node[T, K]
	for _, item := range live {
		key := keyOf(item.value)
		if !item.hasParent {
			roots = append(roots, buildNode(key))
		}
	}

	sortNodes(roots, order, compare)
	assignDepth(roots, 0)
	return newTree(roots), nil
}

func sortNodes[T any, K comparable](nodes []Node[T, K], order map[K]int, compare func(a, b T) int) {
	slices.SortStableFunc(nodes, func(a, b Node[T, K]) int {
		if compare != nil {
			if c := compare(a.Value, b.Value); c != 0 {
				return c
			}
		}
		return cmp.Compare(order[a.Key], order[b.Key])
	})
	for i := range nodes {
		sortNodes(nodes[i].Children, order, compare)
	}
}

func assignDepth[T any, K comparable](nodes []Node[T, K], depth int) {
	for i := range nodes {
		nodes[i].Depth = depth
		for j := range nodes[i].Children {
			parent := nodes[i].Key
			nodes[i].Children[j].Parent = &parent
		}
		assignDepth(nodes[i].Children, depth+1)
	}
}

func detectCycles[K comparable](parentKeys []K, parentBy map[K]K) []K {
	const (
		unvisited = iota
		visiting
		visited
	)

	states := make(map[K]uint8, len(parentBy))
	var cycles []K
	var path []K
	for _, key := range parentKeys {
		if states[key] != unvisited {
			continue
		}

		path = path[:0]
		cur := key
		for states[cur] == unvisited {
			parent, ok := parentBy[cur]
			if !ok {
				break
			}
			states[cur] = visiting
			path = append(path, cur)
			cur = parent
		}
		if states[cur] == visiting {
			cycles = append(cycles, cur)
		}
		for _, node := range path {
			states[node] = visited
		}
	}
	return cycles
}
