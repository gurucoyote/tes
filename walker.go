//go:build windows

package main

import (
	"fmt"

	wa "github.com/hnakamur/w32uiautomation"
)

// walkVisitor is called for every child before the walk descends into it. via
// is the path text up to and including this element. Returning false stops the
// whole walk, not just this branch; the visitor keeps a reference only if it
// calls AddRef itself, because the walk releases everything it collected.
type walkVisitor func(child *wa.IUIAutomationElement, nd node, depth int, via string) bool

// walkStats says what a walk saw and whether it stopped before the end. The
// cut count is what "tree incomplete" is made of; nothing decided it before.
type walkStats struct {
	nodes int
	cut   int
}

// treeRun is the whole result of one printed tree run: how much was seen and,
// when it ended early, why and where. "Nothing there" and "stopped early" are
// different answers, and a reader who only sees the summary cannot tell them
// apart (Phase 4).
type treeRun struct {
	nodes    int
	complete bool
	reason   string
	cutAt    string
}

// summary is the one line a reader gets after the tree.
func (r treeRun) summary() string {
	if r.complete {
		return ""
	}
	where := r.cutAt
	if where == "" {
		where = "the root"
	}
	return fmt.Sprintf("incomplete: %s, stopped at %s", r.reason, where)
}

// walkTree is the one tree walk. Until 14.11.2026 this loop existed four times
// (element search, text search, embedded dialog, find), which meant four
// chances to get the depth rule wrong. It was wrong once: returning false on a
// deep branch ended the whole level, and Word's document body behind the ribbon
// was invisible (fixed 10.11.2026).
//
// A branch that is too deep ends, and the walk goes on with the next sibling.
// stop ends everything when it returns true, which is how a time limit is
// applied without a deadline at every node.
func walkTree(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, stop func() bool, visit walkVisitor) walkStats {
	var st walkStats
	var walk func(x *wa.IUIAutomationElement, depth int, via string) bool
	walk = func(x *wa.IUIAutomationElement, depth int, via string) bool {
		if depth > maxDepth {
			return true
		}
		if stop != nil && stop() {
			st.cut++
			return false
		}
		child, err := walker.GetFirstChildElement(x)
		if err != nil || child == nil {
			return true
		}
		for {
			nd, _ := cachedNode(child)
			st.nodes++
			current := via + "/" + nd.kind
			if !visit(child, nd, depth+1, current) {
				st.cut++
				child.Release()
				return false
			}
			if !walk(child, depth+1, current) {
				child.Release()
				return false
			}
			next, err := walker.GetNextSiblingElement(child)
			child.Release()
			if err != nil || next == nil {
				return true
			}
			child = next
		}
	}
	walk(root, 1, "")
	return st
}
