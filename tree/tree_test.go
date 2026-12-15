package tree

import (
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestBuildAndQuery(t *testing.T) {
	tr, err := testBuilder().Build()
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	roots := tr.Roots()
	if len(roots) != 1 || roots[0].Key != 1 {
		t.Fatalf("Roots() = %+v", roots)
	}

	node, ok := tr.Get(2)
	if !ok || node.Key != 2 || node.Parent == nil || *node.Parent != 1 || node.Depth != 1 {
		t.Fatalf("Get(2) = %+v, %v", node, ok)
	}

	children, ok := tr.Children(1)
	if !ok || keys(children) != "3,2" {
		t.Fatalf("Children(1) = %+v, %v", children, ok)
	}
}

func TestClonedViews(t *testing.T) {
	tr, err := testBuilder().Build()
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	roots := tr.Roots()
	roots = append(roots, Node[item, int]{Key: 99})
	roots[0].Children = append(roots[0].Children, Node[item, int]{Key: 98})
	if roots[0].Children[0].Key != 3 || roots[0].Children[1].Children[0].Key != 4 {
		t.Fatal("appending to a snapshot overwrote descendants")
	}
	roots[0].Value.Name = "mutated"
	roots[0].Children = nil

	root, _ := tr.Get(1)
	if root.Value.Name == "mutated" || len(root.Children) == 0 {
		t.Fatalf("query leaked mutable internals: %+v", root)
	}

	_, err = tr.Walk(func(node Node[item, int], parent *Node[item, int]) bool {
		node.Value.Name = "walk-mutated"
		if node.Key == 2 && (parent == nil || parent.Key != 1) {
			t.Fatalf("parent for node 2 = %+v", parent)
		}
		return true
	})
	if err != nil {
		t.Fatalf("Walk() error = %v", err)
	}
	root, _ = tr.Get(1)
	if root.Value.Name == "walk-mutated" {
		t.Fatalf("walk leaked mutable internals")
	}
}

func TestNilAndMissingQueries(t *testing.T) {
	var tr *Tree[item, int]
	if _, ok := tr.Get(1); ok {
		t.Fatalf("nil Get() ok = true")
	}
	if got := tr.Roots(); got != nil {
		t.Fatalf("nil Roots() = %v", got)
	}
	if _, ok := tr.Children(1); ok {
		t.Fatalf("nil Children() ok = true")
	}
	ok, err := tr.Walk(func(Node[item, int], *Node[item, int]) bool {
		return true
	})
	if !ok || err != nil {
		t.Fatalf("nil Walk() = %v, %v", ok, err)
	}

	tr, err = testBuilder().Build()
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if _, ok := tr.Get(99); ok {
		t.Fatalf("Get(missing) ok = true")
	}
	if _, ok := tr.Children(99); ok {
		t.Fatalf("Children(missing) ok = true")
	}
	if _, err := tr.Walk(nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Walk(nil) error = %v", err)
	}
}

func TestTreeConcurrentReaders(t *testing.T) {
	tr, err := testBuilder().Build()
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			_, _ = tr.Get(2)
			_, _ = tr.Children(1)
			_ = tr.Roots()
			_, _ = tr.Walk(func(Node[item, int], *Node[item, int]) bool { return true })
		})
	}
	wg.Wait()
}

func TestWalkStopsWhenCallbackReturnsFalse(t *testing.T) {
	tr, err := testBuilder().Build()
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	var visited []int
	ok, err := tr.Walk(func(node Node[item, int], _ *Node[item, int]) bool {
		visited = append(visited, node.Key)
		return node.Key != 3
	})
	if ok || err != nil {
		t.Fatalf("Walk() = %v, %v; want false and no error", ok, err)
	}
	if len(visited) != 2 || visited[0] != 1 || visited[1] != 3 {
		t.Fatalf("Walk() visited %v, want stop after 1 and 3", visited)
	}
}

func TestWalkIsolatesFullSnapshots(t *testing.T) {
	tr, err := testBuilder().Build()
	if err != nil {
		t.Fatal(err)
	}
	var retained *Node[item, int]
	_, err = tr.Walk(func(n Node[item, int], parent *Node[item, int]) bool {
		switch n.Key {
		case 1:
			n.Children[1].Children[0].Key = 99
			*n.Children[0].Parent = 99
		case 3:
			if *n.Parent != 1 || parent.Children[1].Children[0].Key != 4 {
				t.Fatal("previous callback changed this snapshot")
			}
			retained = parent
			parent.Children[1].Key = 99
		case 2:
			if parent.Children[1].Key != 2 || n.Children[0].Key != 4 {
				t.Fatal("sibling snapshots overlap")
			}
			*n.Children[0].Parent = 99
			if *parent.Children[1].Children[0].Parent != 2 {
				t.Fatal("node and parent snapshots overlap")
			}
		case 4:
			if *n.Parent != 2 || parent.Key != 2 {
				t.Fatal("unexpected parent")
			}
		}
		return true
	})
	if err != nil || retained == nil || retained.Children[1].Key != 99 {
		t.Fatal("lost retained snapshot")
	}
	if root, ok := tr.Get(1); !ok || root.Children[1].Children[0].Key != 4 || *root.Children[0].Parent != 1 {
		t.Fatal("callback changed tree")
	}
}

func keys(nodes []Node[item, int]) string {
	parts := make([]string, 0, len(nodes))
	for _, n := range nodes {
		parts = append(parts, strconv.Itoa(n.Key))
	}
	return strings.Join(parts, ",")
}
