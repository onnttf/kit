package tree

import (
	"errors"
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
		b.items = append(b.items, builderItem[T, K]{value: v})
	}
	return b
}

func (b *Builder[T, K]) Update(key K, fn func(T) T) *Builder[T, K] {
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
	var errs []error
	for _, op := range b.ops {
		if err := op(&state); err != nil {
			errs = append(errs, err)
		}
	}
	keys, items, validationErrs := state.validate()
	errs = append(errs, validationErrs...)
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return buildTree(keys, items, b.compare), nil
}

type builderState[T any, K comparable] struct {
	items     []builderItem[T, K]
	key       func(T) K
	positions map[K]int
	children  map[K][]K
}

type builderItem[T any, K comparable] struct {
	value     T
	parent    K
	hasParent bool
	deleted   bool
}

type operation[T any, K comparable] func(*builderState[T, K]) error

func (b *Builder[T, K]) state() builderState[T, K] {
	items := slices.Clone(b.items)
	if b.parentFunc != nil {
		for i := range items {
			items[i].parent, items[i].hasParent = b.parentFunc(items[i].value)
		}
	}
	state := builderState[T, K]{items: items, key: b.keyFunc}
	if len(b.ops) > 1 {
		state.positions = make(map[K]int, len(items))
		for i := range items {
			state.positions[b.keyFunc(items[i].value)] = i
		}
		if len(state.positions) != len(items) {
			state.positions = nil
		}
	}
	return state
}

func updateOperation[T any, K comparable](key K, fn func(T) T) operation[T, K] {
	return func(state *builderState[T, K]) error {
		if fn == nil {
			return fmt.Errorf("%w: update function is nil: key=%q", ErrInvalidInput, fmt.Sprint(key))
		}
		idx := state.index(key)
		if idx < 0 {
			return fmt.Errorf("%w: operation=update key=%q", ErrKeyNotFound, fmt.Sprint(key))
		}
		state.items[idx].value = fn(state.items[idx].value)
		if next := state.key(state.items[idx].value); next != key {
			state.children = nil
			if _, duplicate := state.positions[next]; duplicate {
				state.positions = nil
			} else if state.positions != nil {
				delete(state.positions, key)
				state.positions[next] = idx
			}
		}
		return nil
	}
}

func removeOperation[T any, K comparable](key K) operation[T, K] {
	return func(state *builderState[T, K]) error {
		if state.index(key) < 0 {
			return fmt.Errorf("%w: operation=remove key=%q", ErrKeyNotFound, fmt.Sprint(key))
		}

		if state.children == nil {
			state.children = state.childIndex()
		}
		toRemove := make(map[K]struct{})
		stack := []K{key}
		for len(stack) > 0 {
			k := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			stack = append(stack, state.children[k]...)
			delete(state.children, k)
			if state.positions == nil {
				toRemove[k] = struct{}{}
			} else if i, ok := state.positions[k]; ok {
				state.items[i].deleted = true
				delete(state.positions, k)
			}
		}
		if len(toRemove) == 0 {
			return nil
		}
		for i := range state.items {
			if _, ok := toRemove[state.key(state.items[i].value)]; ok {
				state.items[i].deleted = true
			}
		}
		return nil
	}
}

func moveOperation[T any, K comparable](key, parent K) operation[T, K] {
	return func(state *builderState[T, K]) error {
		idx := state.index(key)
		if idx < 0 {
			return fmt.Errorf("%w: operation=move key=%q", ErrKeyNotFound, fmt.Sprint(key))
		}
		if key == parent {
			return fmt.Errorf("%w: operation=move key=%q parent=%q", ErrCycle, fmt.Sprint(key), fmt.Sprint(parent))
		}
		if state.index(parent) < 0 {
			return fmt.Errorf("%w: operation=move key=%q parent=%q", ErrMissingParent, fmt.Sprint(key), fmt.Sprint(parent))
		}
		state.children = nil
		state.items[idx].parent = parent
		state.items[idx].hasParent = true
		return nil
	}
}

func (s *builderState[T, K]) index(key K) int {
	if s.positions != nil {
		if i, ok := s.positions[key]; ok {
			return i
		}
		return -1
	}
	for i, item := range s.items {
		if item.deleted {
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
		if item.deleted || !item.hasParent {
			continue
		}
		out[item.parent] = append(out[item.parent], s.key(item.value))
	}
	return out
}

func (s *builderState[T, K]) validate() ([]K, map[K]*builderItem[T, K], []error) {
	items := make(map[K]*builderItem[T, K], len(s.items))
	keys := make([]K, 0, len(s.items))
	var errs []error
	for i := range s.items {
		item := &s.items[i]
		if item.deleted {
			continue
		}
		key := s.key(item.value)
		if key != key {
			errs = append(errs, fmt.Errorf("%w: key=%q contains NaN", ErrInvalidInput, fmt.Sprint(key)))
			continue
		}
		if _, ok := items[key]; ok {
			errs = append(errs, fmt.Errorf("%w: key=%q", ErrDuplicateKey, fmt.Sprint(key)))
			continue
		}
		items[key] = item
		keys = append(keys, key)
	}
	for _, key := range keys {
		if item := items[key]; item.hasParent && items[item.parent] == nil {
			errs = append(errs, fmt.Errorf("%w: key=%q parent=%q", ErrMissingParent, fmt.Sprint(key), fmt.Sprint(item.parent)))
		}
	}
	for _, key := range detectCycles(keys, items) {
		errs = append(errs, fmt.Errorf("%w: key=%q parent=%q", ErrCycle, fmt.Sprint(key), fmt.Sprint(items[key].parent)))
	}
	return keys, items, errs
}

func buildTree[T any, K comparable](keys []K, items map[K]*builderItem[T, K], compare func(a, b T) int) *Tree[T, K] {
	var rootKeys []K
	childrenBy := make(map[K][]K, len(keys))
	for _, key := range keys {
		item := items[key]
		if item.hasParent {
			childrenBy[item.parent] = append(childrenBy[item.parent], key)
		} else {
			rootKeys = append(rootKeys, key)
		}
	}
	index := make(map[K]*Node[T, K], len(keys))
	buf := make([]Node[T, K], len(keys))
	var build func([]K, *K, int) []Node[T, K]
	build = func(keys []K, parent *K, depth int) []Node[T, K] {
		if compare != nil && len(keys) > 1 {
			slices.SortStableFunc(keys, func(a, b K) int { return compare(items[a].value, items[b].value) })
		}
		start := len(buf)
		nodes := buf[:len(keys)]
		buf = buf[len(keys):]
		for i, key := range keys {
			node := &nodes[i]
			node.Key, node.Value = key, items[key].value
			node.Parent, node.Depth = parent, depth
			if children := childrenBy[key]; len(children) > 0 {
				node.Children = build(children, &node.Key, depth+1)
			} else {
				node.Children = []Node[T, K]{}
			}
			index[key] = node
		}
		subtreeSize := start - len(buf)
		return nodes[:len(nodes):subtreeSize]
	}
	return &Tree[T, K]{roots: build(rootKeys, nil, 0), index: index}
}

func detectCycles[T any, K comparable](keys []K, items map[K]*builderItem[T, K]) []K {
	const (
		unvisited = iota
		visiting
		visited
	)

	states := make(map[K]uint8, len(keys))
	var cycles []K
	var path []K
	for _, key := range keys {
		if states[key] != unvisited {
			continue
		}

		path = path[:0]
		cur := key
		for states[cur] == unvisited {
			item := items[cur]
			if item == nil || !item.hasParent {
				break
			}
			states[cur] = visiting
			path = append(path, cur)
			cur = item.parent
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
