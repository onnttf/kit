# Tree updates

`Builder.Update` queues a function that returns the replacement value.
Each `Build` replays the queue once and checks the resulting tree. Keep
callbacks free of side effects. Later operations still run after an earlier
operation fails.

On failure, `Build` returns a nil tree and joins operation and validation
errors. Use `errors.Is` to check each cause. A missing key identifies the
operation that requested it.

Keep builder mutations separate from concurrent reads and builds.
After a successful build, multiple goroutines can query the tree concurrently.
Synchronize access to mutable data referenced by node values.

```go
builder.Update(1, func(v Item) Item {
    v.ID = 2
    return v
})
```

Go copies references by value. For pointer elements, return a new object.
Copy nested slices, maps or pointers before modifying their contents.

```go
builder.Update(1, func(v *Item) *Item {
    next := *v
    next.ID = 2
    return &next
})
```

## Verification

Use the [builder tests](builder_test.go) to check callback replay, edit
order and joined errors. The [query tests](tree_test.go) cover concurrent
readers, independent snapshots and early termination of traversal.
