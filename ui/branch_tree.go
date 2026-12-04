package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"git-k/app/gitx"
)

// branchTreeNode is one node of the branch tree: a directory named by a
// path segment, which may also be a branch of its own.
type branchTreeNode struct {
	name     string
	path     string
	branch   bool
	current  bool
	children []*branchTreeNode
	count    int
}

// branchTreeRow is one visible line of the branch tree, flattened from
// the nodes with folded groups left out.
type branchTreeRow struct {
	key      string
	label    string
	full     string
	depth    int
	group    bool
	branch   bool
	expanded bool
	current  bool
	count    int
	// desc is branch.<name>.description, when the branch sets one.
	desc string
}

func (n *branchTreeNode) child(name string) *branchTreeNode {
	for _, c := range n.children {
		if c.name == name {
			return c
		}
	}
	return nil
}

// buildBranchTree groups the local branches by their "/" separated name
// segments. The first row is the ALL union; folded groups keep their rows
// out of the list.
func (a *root) buildBranchTree() {
	b := &a.branch
	root := &branchTreeNode{}
	for _, name := range b.branches {
		node := root
		parts := strings.Split(name, "/")
		for i, part := range parts {
			child := node.child(part)
			if child == nil {
				child = &branchTreeNode{name: part, path: strings.Join(parts[:i+1], "/")}
				node.children = append(node.children, child)
			}
			node = child
		}
		node.branch = true
		node.current = name == a.status.Branch
	}
	countBranchNodes(root)
	rows := []branchTreeRow{{
		key:    gitx.AllBranches,
		label:  "全部分支",
		full:   gitx.AllBranches,
		branch: true,
	}}
	appendBranchRows(&rows, root.children, 0, b.collapsed, b.descs)
	b.treeRows = rows
}

// countBranchNodes totals the branches a node and its children hold.
func countBranchNodes(n *branchTreeNode) int {
	if n.branch {
		n.count = 1
	}
	for _, c := range n.children {
		n.count += countBranchNodes(c)
	}
	return n.count
}

func appendBranchRows(rows *[]branchTreeRow, nodes []*branchTreeNode, depth int, collapsed map[string]bool, descs map[string]string) {
	for _, n := range nodes {
		group := len(n.children) > 0
		expanded := !collapsed[n.path]
		row := branchTreeRow{
			key:      n.path,
			label:    n.name,
			full:     n.path,
			depth:    depth,
			group:    group,
			branch:   n.branch,
			expanded: expanded,
			current:  n.current,
			count:    n.count,
		}
		if n.branch {
			row.desc = descs[n.path]
		}
		*rows = append(*rows, row)
		if group && expanded {
			appendBranchRows(rows, n.children, depth+1, collapsed, descs)
		}
	}
}

// toggleBranchGroup folds or unfolds one tree group for the next frame.
func (a *root) toggleBranchGroup(path string) {
	b := &a.branch
	if b.collapsed == nil {
		b.collapsed = make(map[string]bool)
	}
	b.collapsed[path] = !b.collapsed[path]
	b.treeDirty = true
}

// selectMainBranch makes name the line the graph follows, reloading it
// in the background.
func (a *root) selectMainBranch(name string) {
	b := &a.branch
	b.mainPicked = true
	if b.main == name {
		return
	}
	b.main = name
	a.loadLog()
}

// branchTree is the left column's top pane: local branches grouped by
// name segments and folded with a click.
func (a *root) branchTree(c *ui.Context) {
	b := &a.branch
	if b.treeDirty {
		a.buildBranchTree()
		b.treeDirty = false
	}
	ui.Column(c).Fill().MinWidth(0).MinHeight(0).Children(func() {
		a.paneTitle(c, "分支", fmt.Sprintf("%d 个本地分支", len(b.branches)))
		b.treeList.Key = func(i int) any { return b.treeRows[i].key }
		b.treeList.Label = func(i int) string { return b.treeRows[i].label }
		ui.List(c, &b.treeList, len(b.treeRows), func(i int) {
			a.branchTreeRow(c, i)
		}).Grow(1).MinWidth(0).MinHeight(0).Padding(0, 4)
	})
}

func (a *root) branchTreeRow(c *ui.Context, i int) {
	t := c.Theme()
	b := &a.branch
	row := b.treeRows[i]
	selected := row.branch && row.full == b.main
	ui.Row(c).Height(26).PaddingX(4).Gap(2).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Width(float32(row.depth) * 14)
		if row.group {
			chev := ui.ButtonBase(c).Width(18).Height(22).Label("展开/折叠")
			chev.Children(func() {
				txt := "▸"
				if row.expanded {
					txt = "▾"
				}
				ui.Text(c, txt).FontSize(10).TextColor(t.TextMuted)
			})
			if chev.Clicked() {
				a.toggleBranchGroup(row.full)
				c.Invalidate()
			}
		} else {
			ui.Box(c).Width(18)
		}
		// ButtonBase centers its children; a path reads from the left.
		name := ui.ButtonBase(c).Grow(1).MinWidth(0).Height(22).PaddingX(6).Gap(6).
			Justify(ui.Start).AlignItems(ui.Center).Clip().
			Radius(t.Radius).Label(row.label).Tooltip(row.full)
		name.Children(func() {
			txt := ui.Text(c, row.label).FontSize(12).SingleLine()
			switch {
			case selected:
				txt.TextColor(t.Accent).Bold()
			case row.current:
				txt.TextColor(t.Accent)
			default:
				txt.TextColor(t.Text)
			}
			if row.desc != "" {
				// Lobe's Success is already theme-aware: light green on
				// a dark theme, a deeper green readable on a light one.
				ui.Text(c, row.desc).FontSize(11).SingleLine().
					TextColor(t.Success).MinWidth(0).Grow(1).Tooltip(row.desc)
			}
		})
		switch {
		case selected:
			name = name.Background(t.Accent.Alpha(0.14))
		case name.Hovered():
			name = name.Background(t.SurfaceHover)
		}
		if name.Clicked() {
			switch {
			case row.branch:
				a.selectMainBranch(row.full)
			case row.group:
				a.toggleBranchGroup(row.full)
			}
			c.Invalidate()
		}
		if row.group {
			ui.Text(c, strconv.Itoa(row.count)).FontSize(10).
				TextColor(t.TextMuted).Padding(0, 4)
		}
		if row.current {
			ui.Text(c, "●").FontSize(8).TextColor(t.Accent).Tooltip("当前分支")
		}
	})
}
