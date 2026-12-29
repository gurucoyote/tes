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
	// deep says that a branch went on below the depth limit.
	deep bool
	// unreadable counts elements whose cache could not be read at all, and
	// places where the provider failed to name the next element. A tree with
	// unreadable elements is not complete, and the reader should know
	// (Phase 6, tes-p3x).
	unreadable int
}

// whole reports whether the walk saw everything there was.
func (st walkStats) whole() bool { return st.cut == 0 && !st.deep && st.unreadable == 0 }

// hasChild asks whether anything stands below an element, which tells a branch
// that was cut from one that ends right at the depth limit.
func hasChild(walker *wa.IUIAutomationTreeWalker, e *wa.IUIAutomationElement) bool {
	child, err := walker.GetFirstChildElement(e)
	if err != nil || child == nil {
		return false
	}
	child.Release()
	return true
}

// treeRun is the whole result of one printed tree run: how much was seen and,
// when it ended early, why and where. "Nothing there" and "stopped early" are
// different answers, and a reader who only sees the summary cannot tell them
// apart (Phase 4).
type treeRun struct {
	nodes      int
	unreadable int
	complete   bool
	reason     string
	cutAt      string
}

// summary is the one line a reader gets after the tree.
func (r treeRun) summary() string {
	if r.complete {
		// A tree that was read to the end but had elements without a cache is
		// not quite complete either (Phase 6, tes-p3x).
		if r.unreadable > 0 {
			return fmt.Sprintf("complete, but %d elements could not be read", r.unreadable)
		}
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
// The budget ends everything when it is over, which is how a time or step
// limit is applied without a deadline at every node (Phase 8, tes-ebg).
func walkTree(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, b *budget, visit walkVisitor) walkStats {
	var st walkStats
	rootNode, _ := cachedNode(root)
	// web is inherited down the tree: an embedded Chromium child lives under a
	// walk main window, so the class test at the root alone misses it and the
	// web shell rule stayed off in --embed mode (tes-7jj, 16.11.2026).
	web := classIsChromium(rootNode.class)
	// Two depths: the logical one is what a reader counts and what --depth
	// means; the raw one only keeps a wrapper chain from running forever.
	// Empty web shells keep the logical depth and are not counted, which is
	// what makes a page reachable at the same -d (Phase 5).
	rawCap := maxDepth + 16
	var walk func(x *wa.IUIAutomationElement, depth int, rawDepth int, via string, web bool) bool
	walk = func(x *wa.IUIAutomationElement, depth, rawDepth int, via string, web bool) bool {
		if depth > maxDepth || rawDepth > rawCap {
			st.deep = st.deep || hasChild(walker, x)
			return true
		}
		if b.over() {
			st.cut++
			return false
		}
		child, err := walker.GetFirstChildElement(x)
		if err != nil {
			st.unreadable++
		}
		if err != nil || child == nil {
			return true
		}
		for {
			nd, nerr := cachedNode(child)
			if nerr != nil {
				st.unreadable++
				// A vanished element is not worth a visit: skip it and go on
				// with the next sibling.
				if classifyReadError(nerr) == outcomeGone {
					next, gerr := walker.GetNextSiblingElement(child)
					child.Release()
					if gerr != nil {
						st.unreadable++
					}
					if gerr != nil || next == nil {
						return true
					}
					child = next
					continue
				}
			}
			shell := web && isEmptyWebShell(nd)
			if !shell {
				st.nodes++
			}
			logical := depth + 1
			if shell {
				logical = depth
			}
			current := via + "/" + nd.kind
			if !visit(child, nd, logical, current) {
				st.cut++
				child.Release()
				return false
			}
			if !walk(child, logical, rawDepth+1, current, web || classIsChromium(nd.class)) {
				child.Release()
				return false
			}
			next, err := walker.GetNextSiblingElement(child)
			child.Release()
			if err != nil {
				st.unreadable++
			}
			if err != nil || next == nil {
				return true
			}
			child = next
		}
	}
	walk(root, 1, 1, "", web)
	return st
}
