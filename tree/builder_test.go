package tree

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
)

type item struct {
	ID     int
	Parent int
	Name   string
	Sort   int
}

func TestBuildAllowsParentAfterChildAndKeepsInputOrder(t *testing.T) {
	tr, err := NewBuilder[item, int]().
		KeyBy(func(v item) int { return v.ID }).
		ParentBy(func(v item) (int, bool) { return v.Parent, v.Parent != 0 }).
		Add(
			item{ID: 2, Parent: 1, Name: "child b"},
			item{ID: 3, Parent: 1, Name: "child a"},
			item{ID: 1, Name: "root"},
		).
		Build()
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	children, ok := tr.Children(1)
	if !ok || keys(children) != "2,3" {
		t.Fatalf("Children(1) = %+v, %v", children, ok)
	}
}

func TestBuilderPendingEdits(t *testing.T) {
	tr, err := testBuilder().
		Update(2, func(v *item) { v.Name = "changed" }).
		Move(3, 2).
		Remove(4).
		Build()
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	node, _ := tr.Get(2)
	if node.Value.Name != "changed" {
		t.Fatalf("updated value = %+v", node.Value)
	}
	children, _ := tr.Children(2)
	if len(children) != 1 || children[0].Key != 3 {
		t.Fatalf("Children(2) = %+v", children)
	}
	if _, ok := tr.Get(4); ok {
		t.Fatalf("removed key still exists")
	}
}

func TestBuildValidationErrors(t *testing.T) {
	tests := []struct {
		name string
		b    *Builder[item, int]
		want error
	}{
		{
			name: "missing key function",
			b:    NewBuilder[item, int]().Add(item{ID: 1}),
			want: ErrKeyNotSet,
		},
		{
			name: "duplicate key",
			b: NewBuilder[item, int]().
				KeyBy(func(v item) int { return v.ID }).
				Add(item{ID: 1}, item{ID: 1}),
			want: ErrDuplicateKey,
		},
		{
			name: "missing parent",
			b: NewBuilder[item, int]().
				KeyBy(func(v item) int { return v.ID }).
				ParentBy(func(v item) (int, bool) { return v.Parent, v.Parent != 0 }).
				Add(item{ID: 1, Parent: 9}),
			want: ErrMissingParent,
		},
		{
			name: "parent cycle",
			b: NewBuilder[item, int]().
				KeyBy(func(v item) int { return v.ID }).
				ParentBy(func(v item) (int, bool) { return v.Parent, true }).
				Add(item{ID: 1, Parent: 2}, item{ID: 2, Parent: 1}),
			want: ErrCycle,
		},
		{
			name: "move cycle",
			b:    testBuilder().Move(1, 4),
			want: ErrCycle,
		},
		{
			name: "update missing",
			b:    testBuilder().Update(99, func(*item) {}),
			want: ErrKeyNotFound,
		},
		{
			name: "update nil function",
			b:    testBuilder().Update(1, nil),
			want: ErrInvalidInput,
		},
		{
			name: "remove missing",
			b:    testBuilder().Remove(99),
			want: ErrKeyNotFound,
		},
		{
			name: "move missing key",
			b:    testBuilder().Move(99, 1),
			want: ErrKeyNotFound,
		},
		{
			name: "move missing parent",
			b:    testBuilder().Move(2, 99),
			want: ErrMissingParent,
		},
		{
			name: "move self parent",
			b:    testBuilder().Move(2, 2),
			want: ErrCycle,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.b.Build()
			if !errors.Is(err, tt.want) {
				t.Fatalf("Build() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestBuildReportsMissingParentInInputOrder(t *testing.T) {
	b := NewBuilder[item, int]().
		KeyBy(func(v item) int { return v.ID }).
		ParentBy(func(v item) (int, bool) { return v.Parent, true }).
		Add(item{ID: 2, Parent: 9}, item{ID: 1, Parent: 8})
	for range 32 {
		_, err := b.Build()
		if !errors.Is(err, ErrMissingParent) || !strings.Contains(err.Error(), "key=2 parent=9") {
			t.Fatalf("Build() error = %v, want first orphan key=2 parent=9", err)
		}
	}
}

func TestValidateReportsEveryProblem(t *testing.T) {
	b := NewBuilder[item, int]().
		KeyBy(func(v item) int { return v.ID }).
		ParentBy(func(v item) (int, bool) { return v.Parent, true }).
		Add(
			item{ID: 1, Parent: 9},
			item{ID: 1, Parent: 0},
			item{ID: 2, Parent: 2},
			item{ID: 3, Parent: 4},
			item{ID: 4, Parent: 3},
		).
		Update(99, func(*item) {})

	errs := b.Validate()
	for _, want := range []error{ErrKeyNotFound, ErrDuplicateKey, ErrMissingParent, ErrCycle} {
		if !slices.ContainsFunc(errs, func(err error) bool { return errors.Is(err, want) }) {
			t.Fatalf("Validate() = %v, missing %v", errs, want)
		}
	}
	var cycles int
	for _, err := range errs {
		if errors.Is(err, ErrCycle) {
			cycles++
		}
	}
	if cycles != 2 || len(errs) != 5 {
		t.Fatalf("Validate() = %v, want 5 errors including 2 cycles", errs)
	}
}

func TestBuilderClone(t *testing.T) {
	if errs := testBuilder().Validate(); len(errs) != 0 {
		t.Fatalf("Validate() = %v", errs)
	}
	b := testBuilder()
	clone := b.Clone().Add(item{ID: 9, Parent: 99})
	if errs := clone.Validate(); len(errs) == 0 {
		t.Fatalf("Validate() expected missing parent for cloned builder addition")
	}

	if _, err := b.Build(); err != nil {
		t.Fatalf("Build() error = %v", err)
	}
}

func TestRemoveSubtree(t *testing.T) {
	tr, err := testBuilder().Remove(2).Build()
	if err != nil {
		t.Fatalf("Build(remove subtree) error = %v", err)
	}
	if _, ok := tr.Get(2); ok {
		t.Fatalf("removed key 2 still exists")
	}
	if _, ok := tr.Get(4); ok {
		t.Fatalf("removed child key 4 still exists")
	}
}

func BenchmarkBuildDeepTree(b *testing.B) {
	builder := NewBuilder[item, int]().
		KeyBy(func(v item) int { return v.ID }).
		ParentBy(func(v item) (int, bool) { return v.Parent, v.ID != 0 })
	for i := range 4096 {
		builder.Add(item{ID: i, Parent: i - 1})
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := builder.Build(); err != nil {
			b.Fatal(err)
		}
	}
}

func testBuilder() *Builder[item, int] {
	return NewBuilder[item, int]().
		KeyBy(func(v item) int { return v.ID }).
		ParentBy(func(v item) (int, bool) { return v.Parent, v.Parent != 0 }).
		SortFunc(func(a, b item) int { return a.Sort - b.Sort }).
		Add(
			item{ID: 1, Name: "root", Sort: 1},
			item{ID: 2, Parent: 1, Name: "child b", Sort: 2},
			item{ID: 3, Parent: 1, Name: "child a", Sort: 1},
			item{ID: 4, Parent: 2, Name: "leaf", Sort: 1},
		)
}

func TestStableSiblingOrderAndDepth(t *testing.T) {
	tr, err := NewBuilder[item, int]().
		KeyBy(func(v item) int { return v.ID }).
		ParentBy(func(v item) (int, bool) { return v.Parent, v.Parent != 0 }).
		SortFunc(func(a, b item) int { return a.Sort - b.Sort }).
		Add(item{ID: 3, Parent: 1}, item{ID: 2, Parent: 1}, item{ID: 4, Parent: 3}, item{ID: 1}, item{ID: 5}).
		Build()
	if err != nil {
		t.Fatal(err)
	}
	children, ok := tr.Children(1)
	if !ok || keys(children) != "3,2" || keys(tr.Roots()) != "1,5" {
		t.Fatalf("unexpected order: %+v", tr.Roots())
	}
	leaf, ok := tr.Get(4)
	if !ok || leaf.Depth != 2 || leaf.Parent == nil || *leaf.Parent != 3 {
		t.Fatalf("unexpected leaf: %+v", leaf)
	}
}

func TestValidateSkipsSorting(t *testing.T) {
	b := testBuilder().SortFunc(func(item, item) int { t.Fatal("Validate invoked comparator"); return 0 })
	if errs := b.Validate(); len(errs) != 0 {
		t.Fatal(errs)
	}
}

func TestEditsFollowChangedKeys(t *testing.T) {
	b := testBuilder().
		Update(4, func(v *item) { v.ID = 5 }).
		Move(5, 3).
		Remove(2).
		Update(5, func(v *item) { v.Name = "moved" })
	for range 2 {
		tr, err := b.Build()
		if err != nil {
			t.Fatal(err)
		}
		if n, ok := tr.Get(5); !ok || n.Parent == nil || *n.Parent != 3 || n.Value.Name != "moved" {
			t.Fatalf("node = %+v", n)
		}
	}
	if _, err := b.Update(2, func(*item) {}).Build(); !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("removed key: %v", err)
	}
}

func TestBatchEditsForgetRemovedDescendants(t *testing.T) {
	_, err := testBuilder().Remove(2).Move(4, 3).Build()
	if !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("move removed descendant: %v", err)
	}
}

func TestRemoveAfterMoveAndKeyReuse(t *testing.T) {
	tr, err := testBuilder().
		Remove(4).
		Move(3, 2).
		Update(3, func(v *item) { v.ID = 4 }).
		Remove(2).
		Build()
	if err != nil {
		t.Fatal(err)
	}
	if root, ok := tr.Get(1); !ok || len(root.Children) != 0 {
		t.Fatalf("remaining root = %+v", root)
	}
}

func TestRemoveDuplicatesAndCycle(t *testing.T) {
	tr, err := NewBuilder[item, int]().
		KeyBy(func(v item) int { return v.ID }).
		ParentBy(func(v item) (int, bool) { return v.Parent, v.Parent != 0 }).
		Add(item{ID: 1, Parent: 2}, item{ID: 2, Parent: 1}, item{ID: 2}, item{ID: 3}).
		Remove(1).Update(3, func(v *item) { v.Name = "kept" }).Build()
	if err != nil {
		t.Fatal(err)
	}
	if roots := tr.Roots(); len(roots) != 1 || roots[0].Value.Name != "kept" {
		t.Fatalf("roots = %+v", roots)
	}
}

func TestUpdateResolvesTemporaryDuplicate(t *testing.T) {
	tr, err := testBuilder().Update(3, func(v *item) { v.ID = 2 }).Update(2, func(v *item) { v.ID = 3 }).Build()
	if err != nil {
		t.Fatal(err)
	}
	if n, ok := tr.Get(3); !ok || n.Value.Name != "child b" {
		t.Fatalf("changed wrong duplicate: %+v", n)
	}
}

func TestRejectNaNKey(t *testing.T) {
	b := NewBuilder[float64, float64]().KeyBy(func(v float64) float64 { return v }).Add(math.NaN())
	if errs := b.Validate(); len(errs) != 1 || !errors.Is(errs[0], ErrInvalidInput) {
		t.Fatalf("Validate() = %v", errs)
	}
	if _, err := b.Build(); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Build() error = %v", err)
	}
}
