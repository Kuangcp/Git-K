package ui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"git-k/app/gitx"
)

// The branch tab loads the graph, shows the first commit's files, and
// renders a file's diff with the shared diff body.
func TestBranchPane(t *testing.T) {
	dir := newRepo(t)
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "first")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello\nsecond\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := NewRoot(dir)
	defer r.stopWatch()
	tt := ui.NewTester(r.View, 1200, 800)
	tt.Frame()
	for _, want := range []string{"工作区", "分支"} {
		if !tt.HasText(want) {
			t.Fatalf("top bar missing %q: %v", want, tt.Texts())
		}
	}

	tt.Key(ui.Ctrl, ui.Key2)
	tt.Frame()
	if r.pane != paneBranches {
		t.Fatal("Ctrl+2 did not open the branch pane")
	}
	if len(r.branch.commits) != 1 || r.branch.commits[0].Subject != "first" {
		t.Fatalf("commits: %+v", r.branch.commits)
	}
	if r.branch.main != "main" || !containsString(r.branch.branches, "main") {
		t.Fatalf("main line: %q branches=%v", r.branch.main, r.branch.branches)
	}
	if len(r.branch.files) != 1 || r.branch.files[0].path != "a.txt" {
		t.Fatalf("files: %+v", r.branch.files)
	}
	for _, want := range []string{"提交图", "first", "a.txt", "修改的文件 1"} {
		if !tt.HasText(want) {
			t.Fatalf("branch pane missing %q: %v", want, tt.Texts())
		}
	}
	if r.branch.fileSel != -1 || len(r.branch.groupFiles) != 1 || r.branch.groupAdded == 0 {
		t.Fatalf("default stacked diff: sel=%d files=%d added=%d",
			r.branch.fileSel, len(r.branch.groupFiles), r.branch.groupAdded)
	}
	if tt.HasText("全部暂存") {
		t.Fatalf("workspace staging action shown in branch pane: %v", tt.Texts())
	}

	r.selectCommitFile(0)
	tt.Frame()
	if r.branch.fileSel != 0 || r.branch.mode != diffPatch || r.branch.diffAdded == 0 ||
		!r.branch.diff.FitContent {
		t.Fatalf("commit diff: sel=%d mode=%v added=%d",
			r.branch.fileSel, r.branch.mode, r.branch.diffAdded)
	}
	r.selectCommitGroup()
	tt.Frame()
	if r.branch.fileSel != -1 || len(r.branch.groupFiles) != 1 {
		t.Fatalf("back to stacked diff: sel=%d files=%d",
			r.branch.fileSel, len(r.branch.groupFiles))
	}

	tt.Key(ui.Ctrl, ui.Key1)
	tt.Frame()
	if r.pane != paneWorkspace || !tt.HasText("提交摘要") {
		t.Fatalf("Ctrl+1 did not return to the workspace")
	}
}

// layoutGraph puts a merge's parents in lanes below the merge.
func TestLayoutGraph(t *testing.T) {
	commits := []gitx.Commit{
		{Hash: "c3", Parents: []string{"c1", "c2"}},
		{Hash: "c2", Parents: []string{"c1"}},
		{Hash: "c1"},
	}
	rows := layoutGraph(commits)
	if len(rows) != 3 {
		t.Fatalf("rows: %d", len(rows))
	}
	if rows[0].col != 0 || len(rows[0].after) != 2 {
		t.Fatalf("merge row: %+v", rows[0])
	}
	if len(rows[0].edges) != 2 || rows[0].edges[0] != 0 || rows[0].edges[1] != 1 {
		t.Fatalf("merge edges: %+v", rows[0].edges)
	}
	if len(rows[0].afterNew) != 2 || rows[0].afterNew[0] || !rows[0].afterNew[1] {
		t.Fatalf("merge new lanes: %+v", rows[0].afterNew)
	}
	if !rows[0].merge || rows[1].merge {
		t.Fatalf("merge flags: %v %v", rows[0].merge, rows[1].merge)
	}
	if rows[1].afterNew[0] {
		t.Fatalf("existing lane marked new: %+v", rows[1].afterNew)
	}
	if len(rows[2].after) != 0 {
		t.Fatalf("root should close its lane: %+v", rows[2])
	}
}

// Refs split into chips, with HEAD's branch marked as current.
func TestParseRefs(t *testing.T) {
	chips := parseRefs("HEAD -> main, tag: v1, dev")
	if len(chips) != 3 {
		t.Fatalf("chips: %+v", chips)
	}
	if chips[0].name != "main" || !chips[0].current {
		t.Fatalf("head chip: %+v", chips[0])
	}
	if chips[1].name != "v1" || !chips[1].tag {
		t.Fatalf("tag chip: %+v", chips[1])
	}
	if chips[2].name != "dev" || chips[2].current || chips[2].tag {
		t.Fatalf("branch chip: %+v", chips[2])
	}
}

func TestCommitIDCopyLength(t *testing.T) {
	if got := commitID("0123456789abcdef"); got != "0123456" {
		t.Fatalf("commitID = %q", got)
	}
	if got := commitID("abc"); got != "abc" {
		t.Fatalf("short commitID = %q", got)
	}
}

// The appearance settings offer the GPU renderer switch.
func TestSettingsShowsRenderer(t *testing.T) {
	app := NewApp(nil)
	app.settingsOpen = true
	app.settingsTab = 1
	tt := ui.NewTester(app.View, 1280, 820)
	tt.Frame()
	if !tt.HasText("启用 GPU 渲染") || !tt.HasText("重启 Git-K 生效") {
		t.Fatalf("renderer setting missing: %v", tt.Texts())
	}
}

// Two branches forked from one commit draw their other lane curving into
// the fork commit, and a branch tip starts without a line above it.
func TestLayoutGraphFork(t *testing.T) {
	commits := []gitx.Commit{
		{Hash: "c", Parents: []string{"b"}},
		{Hash: "d", Parents: []string{"b"}},
		{Hash: "b", Parents: []string{"a"}},
		{Hash: "a"},
	}
	rows := layoutGraph(commits)
	if !rows[0].tip || !rows[1].tip {
		t.Fatalf("tips: %v %v", rows[0].tip, rows[1].tip)
	}
	if len(rows[2].incoming) != 1 || rows[2].incoming[0] != 1 {
		t.Fatalf("fork incoming: %+v", rows[2].incoming)
	}
	if len(rows[2].after) != 1 || rows[2].after[0] != "a" {
		t.Fatalf("fork after: %+v", rows[2].after)
	}
}

// The branch tree groups names by "/", folds a group with a click, and
// makes a clicked branch the graph's main line.
func TestBranchTree(t *testing.T) {
	dir := newRepo(t)
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "base")
	git(t, dir, "checkout", "-q", "-b", "feature/aaa")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("aaa\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "aaa work")
	git(t, dir, "checkout", "-q", "main")
	git(t, dir, "checkout", "-q", "-b", "feature/bbb")
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("bbb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "b.txt")
	git(t, dir, "commit", "-q", "-m", "bbb work")
	git(t, dir, "checkout", "-q", "main")
	git(t, dir, "config", "branch.feature/aaa.description", "第一个功能分支")

	r := NewRoot(dir)
	defer r.stopWatch()
	tt := ui.NewTester(r.View, 1200, 800)
	tt.Frame()
	tt.Key(ui.Ctrl, ui.Key2)
	tt.Frame()

	labels := func() []string {
		var out []string
		for _, row := range r.branch.treeRows {
			out = append(out, row.label)
		}
		return out
	}
	want := []string{"全部分支", "feature", "aaa", "bbb", "main"}
	if got := labels(); !slices.Equal(got, want) {
		t.Fatalf("tree rows: %v, want %v", got, want)
	}
	if rows := r.branch.treeRows; !rows[1].group || rows[1].count != 2 || rows[2].depth != 1 {
		t.Fatalf("feature group: %+v", rows[1])
	}
	if rows := r.branch.treeRows; rows[2].desc != "第一个功能分支" || rows[3].desc != "" {
		t.Fatalf("descriptions: %q / %q", rows[2].desc, rows[3].desc)
	}
	if !tt.HasText("第一个功能分支") {
		t.Fatalf("branch description missing: %v", tt.Texts())
	}
	// The row's content reads from the left edge rather than centered:
	// the description sits just after the name, near the row's start.
	row, ok := tt.Find("aaa")
	if !ok {
		t.Fatalf("aaa row missing: %v", tt.Texts())
	}
	desc, ok := tt.Find("第一个功能分支")
	if !ok {
		t.Fatalf("description row missing: %v", tt.Texts())
	}
	if desc.X < row.X+30 || desc.X > row.X+140 {
		t.Fatalf("description at %v, not left-aligned in row %v", desc, row)
	}
	for _, row := range r.branch.treeRows {
		if row.label == "main" && !row.current {
			t.Fatalf("main should be the current branch: %+v", row)
		}
	}

	if err := tt.Click("feature"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := labels(); !slices.Equal(got, []string{"全部分支", "feature", "main"}) {
		t.Fatalf("folded tree rows: %v", got)
	}
	if err := tt.Click("feature"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if err := tt.Click("aaa"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if r.branch.main != "feature/aaa" || !r.branch.mainPicked {
		t.Fatalf("main line: %q picked=%v", r.branch.main, r.branch.mainPicked)
	}
	if len(r.branch.commits) != 2 || r.branch.commits[0].Subject != "aaa work" {
		t.Fatalf("feature/aaa graph: %+v", r.branch.commits)
	}
	selected := 0
	for _, row := range r.branch.treeRows {
		if row.branch && row.full == "feature/aaa" {
			selected++
		}
	}
	if selected != 1 {
		t.Fatalf("feature/aaa row missing: %+v", r.branch.treeRows)
	}
}
