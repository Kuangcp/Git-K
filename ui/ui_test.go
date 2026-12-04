package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"git-k/app/gitx"
	"git-k/app/settings"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func readFile(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// gitMayFail runs git and returns its output when it exits nonzero, as a
// merge with conflicts does.
func gitMayFail(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("git %v succeeded, want a conflict", args)
	}
	return string(out)
}

func newRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "config", "user.name", "Test")
	git(t, dir, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// newConflictRepo makes a repository whose merge of side into main left
// a.txt conflicted.
func newConflictRepo(t *testing.T) string {
	t.Helper()
	dir := newRepo(t)
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("base\n")
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "base")
	git(t, dir, "checkout", "-q", "-b", "side")
	write("side\n")
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "side")
	git(t, dir, "checkout", "-q", "main")
	write("main\n")
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "main")
	gitMayFail(t, dir, "merge", "side")
	return dir
}

// The three panes show up, the untracked file is diffed, staging moves it
// to the staged group, and the commit button creates a commit.
func TestStatusDiffCommit(t *testing.T) {
	dir := newRepo(t)
	r := NewRoot(dir)
	defer r.stopWatch()
	tt := ui.NewTester(r.View, 1100, 800)
	tt.Frame()

	for _, want := range []string{"状态", "提交摘要", "a.txt", "未跟踪"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in %v", want, tt.Texts())
		}
	}
	if r.diffMode != diffPatch || r.diffAdded == 0 {
		t.Fatalf("diff not loaded: mode=%v added=%d err=%q", r.diffMode, r.diffAdded, r.diffErr)
	}

	r.stageSelected()
	tt.Frame()
	if !tt.HasText("已暂存 1") {
		t.Fatalf("staged count missing: %v", tt.Texts())
	}
	if r.status.Count(gitx.Staged) != 1 {
		t.Fatalf("status after stage: %+v", r.status.Rows)
	}

	r.summary = "test: add a.txt"
	r.body.Reset("body")
	tt.Frame()
	if err := tt.Click("提交"); err != nil {
		t.Fatalf("click commit: %v", err)
	}
	tt.Frame()
	if r.commitErr != "" {
		t.Fatalf("commit error: %s", r.commitErr)
	}
	if r.status.Total() != 0 {
		t.Fatalf("status after commit: %+v", r.status.Rows)
	}
	tt.Frame()
	if r.diffMode != diffNone || r.diffPath != "" {
		t.Fatalf("stale diff after commit: mode=%v path=%q", r.diffMode, r.diffPath)
	}
	if got := git(t, dir, "log", "-1", "--format=%B"); got != "test: add a.txt\n\nbody\n\n" && got != "test: add a.txt\n\nbody\n" {
		t.Fatalf("commit message: %q", got)
	}
}

// A second click on an already chosen row does not reload the same diff.
func TestDiffCacheKey(t *testing.T) {
	dir := newRepo(t)
	r := NewRoot(dir)
	tt := ui.NewTester(r.View, 1100, 800)
	tt.Frame()
	key := r.diffKey
	tt.Frame()
	if r.diffKey != key {
		t.Fatalf("diff key changed without a status change: %q -> %q", key, r.diffKey)
	}
}

// Editing the selected file again must reload its patch even though the
// index did not change.
func TestDiffReloadsOnWorktreeEdit(t *testing.T) {
	dir := newRepo(t)
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "base")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello\none\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := NewRoot(dir)
	tt := ui.NewTester(r.View, 1100, 800)
	tt.Frame()
	if r.diffAdded != 1 {
		t.Fatalf("first diff: added=%d err=%q", r.diffAdded, r.diffErr)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello\none\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.refreshStatus()
	tt.Frame()
	if r.diffAdded != 2 {
		t.Fatalf("diff did not reload: added=%d err=%q", r.diffAdded, r.diffErr)
	}
}

// Clicking a row chooses it and loads that file's diff.
func TestClickRowSelectsDiff(t *testing.T) {
	dir := newRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("second\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := NewRoot(dir)
	tt := ui.NewTester(r.View, 1100, 800)
	tt.Frame()
	if r.diffPath != "a.txt" {
		t.Fatalf("initial diff path: %q", r.diffPath)
	}
	if err := tt.Click("b.txt"); err != nil {
		t.Fatalf("click b.txt: %v", err)
	}
	tt.Frame()
	if r.diffPath != "b.txt" {
		t.Fatalf("diff path after click: %q", r.diffPath)
	}
	if r.diffAdded != 1 || r.diffMode != diffPatch {
		t.Fatalf("b.txt diff: mode=%v added=%d err=%q", r.diffMode, r.diffAdded, r.diffErr)
	}
}

// Double-clicking an unstaged file stages it, and double-clicking it in
// the staged group unstages it.
func TestDoubleClickTogglesStage(t *testing.T) {
	dir := newRepo(t)
	r := NewRoot(dir)
	defer r.stopWatch()
	tt := ui.NewTester(r.View, 1100, 800)
	tt.Frame()

	double := func(code string) {
		t.Helper()
		rect, ok := tt.Find(code)
		if !ok {
			t.Fatalf("status code %q missing: %v", code, tt.Texts())
		}
		x, y := rect.X+rect.W/2, rect.Y+rect.H/2
		tt.ClickAt(x, y)
		tt.ClickAt(x, y)
		tt.Frame()
	}

	double("?")
	if got := r.status.Count(gitx.Staged); got != 1 {
		t.Fatalf("after double click: staged=%d rows=%+v", got, r.status.Rows)
	}
	if !tt.HasText("已暂存") {
		t.Fatalf("staged group missing: %v", tt.Texts())
	}

	double("A")
	if got := r.status.Count(gitx.Staged); got != 0 {
		t.Fatalf("after second double click: staged=%d rows=%+v", got, r.status.Rows)
	}
	if got := r.status.Count(gitx.Modified) + r.status.Count(gitx.Untracked); got != 1 {
		t.Fatalf("file did not return unstaged: rows=%+v", r.status.Rows)
	}
}

// Double-clicking a conflicted file stages it, which resolves the
// conflict, as Ctrl+S does.
func TestDoubleClickStagesConflict(t *testing.T) {
	dir := newConflictRepo(t)
	r := NewRoot(dir)
	defer r.stopWatch()
	tt := ui.NewTester(r.View, 1100, 800)
	tt.Frame()
	if got := r.status.Count(gitx.Unmerged); got != 1 {
		t.Fatalf("conflict rows: %+v", r.status.Rows)
	}

	rect, ok := tt.Find("U")
	if !ok {
		t.Fatalf("conflict code missing: %v", tt.Texts())
	}
	x, y := rect.X+rect.W/2, rect.Y+rect.H/2
	tt.ClickAt(x, y)
	tt.ClickAt(x, y)
	tt.Frame()

	if got := r.status.Count(gitx.Unmerged); got != 0 {
		t.Fatalf("conflict left after double click: %+v", r.status.Rows)
	}
	if got := r.status.Count(gitx.Staged); got != 1 {
		t.Fatalf("staged after double click: %+v", r.status.Rows)
	}
}

// A staged modification or rename reads green like a staged addition;
// the same M in the working tree keeps the warning color.
func TestStagedCodeColors(t *testing.T) {
	th := ui.LightTheme()
	if got := codeColor(th, gitx.Staged, 'M'); got != th.Success {
		t.Fatalf("staged M color: %v, want success %v", got, th.Success)
	}
	if got := codeColor(th, gitx.Staged, 'R'); got != th.Success {
		t.Fatalf("staged R color: %v, want success %v", got, th.Success)
	}
	if got := codeColor(th, gitx.Modified, 'M'); got != th.Warning {
		t.Fatalf("modified M color: %v, want warning %v", got, th.Warning)
	}
	if got := codeColor(th, gitx.Staged, 'D'); got != th.Danger {
		t.Fatalf("staged D color: %v, want danger %v", got, th.Danger)
	}
}

// The context menu of an untracked file deletes it only after the alert
// is answered, and canceling leaves the file alone.
func TestDeleteUntrackedFileAsksFirst(t *testing.T) {
	dir := newRepo(t)
	r := NewRoot(dir)
	defer r.stopWatch()
	tt := ui.NewTester(r.View, 1100, 800)
	tt.Frame()

	ask := func() {
		t.Helper()
		rect, ok := tt.Find("?")
		if !ok {
			t.Fatalf("untracked code missing: %v", tt.Texts())
		}
		tt.RightClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
		if err := tt.ChooseMenuItem("删除文件…"); err != nil {
			t.Fatalf("choose delete: %v", err)
		}
		tt.Frame()
		if !tt.HasText("删除文件？") {
			t.Fatalf("confirmation missing: %v", tt.Texts())
		}
	}

	ask()
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("click cancel: %v", err)
	}
	tt.Frame()
	if _, err := os.Stat(filepath.Join(dir, "a.txt")); err != nil {
		t.Fatalf("cancel removed the file: %v", err)
	}
	if got := r.status.Total(); got != 1 {
		t.Fatalf("after cancel: %d changes, want 1", got)
	}

	ask()
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("click delete: %v", err)
	}
	tt.Frame()
	if _, err := os.Stat(filepath.Join(dir, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("file still exists after delete: %v", err)
	}
	if got := r.status.Total(); got != 0 {
		t.Fatalf("after delete: %d changes, want 0", got)
	}
}

// A context menu action applies to every chosen row when the row clicked
// is one of them.
func TestContextMenuStagesSelection(t *testing.T) {
	dir := newRepo(t)
	for _, name := range []string{"b.txt", "z.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := NewRoot(dir)
	defer r.stopWatch()
	tt := ui.NewTester(r.View, 1100, 800)
	tt.Frame()

	first, ok := tt.Find("?")
	if !ok {
		t.Fatalf("untracked code missing: %v", tt.Texts())
	}
	z, ok := tt.Find("z.txt")
	if !ok {
		t.Fatalf("z.txt missing: %v", tt.Texts())
	}
	tt.ClickAt(first.X+first.W/2, first.Y+first.H/2)
	if err := tt.ClickWith(ui.Shift, "z.txt"); err != nil {
		t.Fatalf("extend selection: %v", err)
	}
	tt.RightClickAt(z.X+z.W/2, z.Y+z.H/2)
	if err := tt.ChooseMenuItem("暂存"); err != nil {
		t.Fatalf("choose stage: %v", err)
	}
	tt.Frame()
	if got := r.status.Count(gitx.Staged); got != 3 {
		t.Fatalf("staged %d rows, want 3: %+v", got, r.status.Rows)
	}
	if got := r.status.Count(gitx.Untracked); got != 0 {
		t.Fatalf("untracked %d rows, want 0", got)
	}
}

func TestContextMenuDeletesSelection(t *testing.T) {
	dir := newRepo(t)
	for _, name := range []string{"b.txt", "z.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := NewRoot(dir)
	defer r.stopWatch()
	tt := ui.NewTester(r.View, 1100, 800)
	tt.Frame()

	first, ok := tt.Find("?")
	if !ok {
		t.Fatalf("untracked code missing: %v", tt.Texts())
	}
	z, ok := tt.Find("z.txt")
	if !ok {
		t.Fatalf("z.txt missing: %v", tt.Texts())
	}
	tt.ClickAt(first.X+first.W/2, first.Y+first.H/2)
	if err := tt.ClickWith(ui.Shift, "z.txt"); err != nil {
		t.Fatalf("extend selection: %v", err)
	}
	tt.RightClickAt(z.X+z.W/2, z.Y+z.H/2)
	if err := tt.ChooseMenuItem("删除 3 个文件…"); err != nil {
		t.Fatalf("choose delete: %v", err)
	}
	tt.Frame()
	if !tt.HasText("3 个未跟踪的文件") {
		t.Fatalf("confirmation missing the count: %v", tt.Texts())
	}
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("click delete: %v", err)
	}
	tt.Frame()
	for _, name := range []string{"a.txt", "b.txt", "z.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s still exists: %v", name, err)
		}
	}
	if got := r.status.Total(); got != 0 {
		t.Fatalf("after delete: %d changes, want 0", got)
	}
}

// Clicking the group bar shows every file of the group, and clicking
// the active chip, or a file row, returns to one file.
func TestGroupHeaderShowsAllDiffs(t *testing.T) {
	dir := newRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("second\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := NewRoot(dir)
	defer r.stopWatch()
	tt := ui.NewTester(r.View, 1100, 800)
	tt.Frame()
	bRow, ok := tt.Find("b.txt")
	if !ok {
		t.Fatalf("b.txt missing: %v", tt.Texts())
	}

	if err := tt.Click("未跟踪 2"); err != nil {
		t.Fatalf("click group chip: %v", err)
	}
	tt.Frame()
	if len(r.groupDiffs) != 2 {
		t.Fatalf("group rows: %d, want 2", len(r.groupDiffs))
	}
	if r.cur != -1 || r.chosen.Len() != 0 {
		t.Fatalf("file selection kept: cur=%d chosen=%d", r.cur, r.chosen.Len())
	}
	if len(r.groupFiles) != 2 {
		t.Fatalf("group files: %d, want 2", len(r.groupFiles))
	}
	for i, want := range []string{"a.txt", "b.txt"} {
		f := r.groupFiles[i]
		if f.path != want || f.mode != diffPatch {
			t.Fatalf("group file %d: path=%q mode=%v", i, f.path, f.mode)
		}
	}
	stat := r.groupStat.String()
	for _, want := range []string{"a.txt", "b.txt", "2 files changed", "2 insertions(+)"} {
		if !strings.Contains(stat, want) {
			t.Fatalf("group stat missing %q:\n%s", want, stat)
		}
	}
	if !tt.HasText("2 个文件") {
		t.Fatalf("group count missing: %v", tt.Texts())
	}

	// A status refresh keeps the group chosen.
	r.refreshStatus()
	tt.Frame()
	if len(r.groupDiffs) != 2 || len(r.groupFiles) != 2 {
		t.Fatalf("group lost after refresh: rows=%d files=%d", len(r.groupDiffs), len(r.groupFiles))
	}

	// Click the group row again to deselect
	if err := tt.Click("未跟踪 2"); err != nil {
		t.Fatalf("click group chip again: %v", err)
	}
	tt.Frame()
	if len(r.groupDiffs) != 0 || r.diffPath != "a.txt" || r.diffMode != diffPatch {
		t.Fatalf("after closing group: rows=%d path=%q mode=%v", len(r.groupDiffs), r.diffPath, r.diffMode)
	}

	// Reopen group and click a different file row to leave it
	if err := tt.Click("未跟踪 2"); err != nil {
		t.Fatalf("click group chip: %v", err)
	}
	tt.Frame()
	tt.ClickAt(bRow.X+bRow.W/2, bRow.Y+bRow.H/2)
	tt.Frame()
	if len(r.groupDiffs) != 0 || r.diffPath != "b.txt" {
		t.Fatalf("after clicking file: rows=%d path=%q", len(r.groupDiffs), r.diffPath)
	}
}

// Ctrl+Q minimizes the window instead of quitting the app.
func TestMinimizeShortcut(t *testing.T) {
	dir := newRepo(t)
	app := NewApp(nil)
	if err := app.open(dir); err != nil {
		t.Fatal(err)
	}
	minimized := false
	app.minimize = func() { minimized = true }
	tt := ui.NewTester(app.View, 1100, 800)
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyQ)
	if !minimized {
		t.Fatal("Ctrl+Q did not minimize")
	}
}

// Split ratios load from settings, and a moved split is saved.
func TestLayoutPersists(t *testing.T) {
	dir := newRepo(t)
	path := filepath.Join(t.TempDir(), "settings.json")
	store, err := settings.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	r := NewRootWithSettings(dir, store)
	defer r.stopWatch()
	tt := ui.NewTester(r.View, 1100, 800)
	tt.Frame()
	if r.sidePercent != 48 || r.commitPercent != 44 {
		t.Fatalf("default layout: %v / %v", r.sidePercent, r.commitPercent)
	}

	r.sidePercent = 61
	r.commitPercent = 37
	r.branchGraphPercent = 44
	r.branchTreePercent = 57
	r.branchDetailPercent = 61
	tt.Frame()
	if err := store.Flush(); err != nil {
		t.Fatal(err)
	}

	loaded, err := settings.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded.Config().Layout; got.SidePercent != 61 || got.CommitPercent != 37 ||
		got.BranchGraphPercent != 44 || got.BranchTreePercent != 57 || got.BranchDetailPercent != 61 {
		t.Fatalf("saved layout: %+v", got)
	}
	r2 := NewRootWithSettings(dir, loaded)
	defer r2.stopWatch()
	if r2.sidePercent != 61 || r2.commitPercent != 37 ||
		r2.branchGraphPercent != 44 || r2.branchTreePercent != 57 || r2.branchDetailPercent != 61 {
		t.Fatalf("loaded layout: %+v", loaded.Config().Layout)
	}
}

// The lazy constructor leaves the first status read to the caller, so
// the window can show first.
func TestLazyRoot(t *testing.T) {
	dir := newRepo(t)
	r := NewRootLazy(dir, nil)
	defer r.stopWatch()
	if r.loaded || len(r.entries) != 0 {
		t.Fatalf("lazy root loaded before refresh: loaded=%v entries=%d", r.loaded, len(r.entries))
	}
	r.refreshStatus()
	if !r.loaded || len(r.entries) == 0 {
		t.Fatalf("refresh did not load: loaded=%v entries=%d", r.loaded, len(r.entries))
	}
}

// Ctrl+M loads the last commit's message and index, and the next commit
// amends it.
func TestAmendShortcut(t *testing.T) {
	dir := newRepo(t)
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "first\n\nbody")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "a.txt") // reset by Ctrl+M
	r := NewRoot(dir)
	defer r.stopWatch()
	tt := ui.NewTester(r.View, 1100, 800)
	tt.Frame()

	tt.Key(ui.Ctrl, ui.KeyM)
	tt.Frame()
	if !r.amendMode || r.summary != "first" || r.body.String() != "body" {
		t.Fatalf("amend load: mode=%v summary=%q body=%q", r.amendMode, r.summary, r.body.String())
	}
	if r.status.HasStaged() {
		t.Fatalf("index not reset: %+v", r.status.Rows)
	}

	r.summary = "first edited"
	r.doCommit()
	tt.Frame()
	if r.commitErr != "" {
		t.Fatalf("amend commit: %s", r.commitErr)
	}
	if got := git(t, dir, "rev-list", "--count", "HEAD"); strings.TrimSpace(got) != "1" {
		t.Fatalf("commit count: %q", got)
	}
	if got := git(t, dir, "log", "-1", "--format=%B"); !strings.HasPrefix(got, "first edited") {
		t.Fatalf("amended message: %q", got)
	}
}

// Ctrl+L pulls the current branch's upstream.
func TestPullShortcut(t *testing.T) {
	dir := newRepo(t)
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "first")
	origin := t.TempDir()
	git(t, origin, "init", "--bare", "-q", "-b", "main")
	git(t, dir, "remote", "add", "origin", origin)
	git(t, dir, "push", "-q", "-u", "origin", "main")

	other := t.TempDir()
	git(t, other, "clone", "-q", origin, ".")
	if err := os.WriteFile(filepath.Join(other, "b.txt"), []byte("upstream\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, other, "add", "b.txt")
	git(t, other, "commit", "-q", "-m", "upstream")
	git(t, other, "push", "-q")

	r := NewRoot(dir)
	defer r.stopWatch()
	tt := ui.NewTester(r.View, 1100, 800)
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyL)
	tt.Frame()
	if _, err := os.Stat(filepath.Join(dir, "b.txt")); err != nil {
		t.Fatalf("pull did not bring the file: %v (note %q)", err, r.note)
	}
}

// Reverting a modified file asks first, and only discards when confirmed.
func TestRevertModifiedFile(t *testing.T) {
	dir := newRepo(t)
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "base")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := NewRoot(dir)
	defer r.stopWatch()
	tt := ui.NewTester(r.View, 1100, 800)
	tt.Frame()

	open := func() {
		t.Helper()
		rect, ok := tt.Find("M")
		if !ok {
			t.Fatalf("modified code missing: %v", tt.Texts())
		}
		tt.RightClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
		if err := tt.ChooseMenuItem("撤销修改…"); err != nil {
			t.Fatalf("choose revert: %v", err)
		}
		tt.Frame()
		if !tt.HasText("撤销修改？") {
			t.Fatalf("confirmation missing: %v", tt.Texts())
		}
	}

	open()
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("click cancel: %v", err)
	}
	tt.Frame()
	if got := readFile(t, dir, "a.txt"); got != "changed\n" {
		t.Fatalf("cancel reverted the file: %q", got)
	}

	open()
	if err := tt.Click("撤销"); err != nil {
		t.Fatalf("click revert: %v", err)
	}
	tt.Frame()
	if got := readFile(t, dir, "a.txt"); got != "hello\n" {
		t.Fatalf("revert content: %q", got)
	}
	if got := r.status.Total(); got != 0 {
		t.Fatalf("status after revert: %d changes", got)
	}
}

// Ctrl+P pushes the current branch.
func TestPushShortcut(t *testing.T) {
	dir := newRepo(t)
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "first")
	bare := t.TempDir()
	git(t, bare, "init", "--bare", "-q")
	git(t, dir, "remote", "add", "origin", bare)
	git(t, dir, "push", "-q", "-u", "origin", "main")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("second\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "second")

	r := NewRoot(dir)
	defer r.stopWatch()
	tt := ui.NewTester(r.View, 1100, 800)
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyP)
	tt.Frame()
	if got := git(t, bare, "log", "-1", "--format=%s", "main"); strings.TrimSpace(got) != "second" {
		t.Fatalf("pushed commit: %q (note %q)", got, r.note)
	}
}

// Status notes disappear after their lifetime.
func TestNoteExpires(t *testing.T) {
	old := noteLifetime
	noteLifetime = 10 * time.Millisecond
	defer func() { noteLifetime = old }()
	dir := newRepo(t)
	r := NewRoot(dir)
	defer r.stopWatch()
	tt := ui.NewTester(r.View, 1100, 800)
	tt.Frame()
	r.setNote("提交成功")
	tt.Frame()
	if r.note == "" {
		t.Fatal("note did not show")
	}
	time.Sleep(30 * time.Millisecond)
	tt.Frame()
	if r.note != "" {
		t.Fatalf("note did not expire: %q", r.note)
	}
}

func TestMessageComposition(t *testing.T) {
	a := &root{summary: "feat: summary ", body: nil}
	a.body = editor.NewBuffer("line one\nline two\n")
	if got, want := a.message(), "feat: summary\n\nline one\nline two\n"; got != want {
		t.Fatalf("message: %q, want %q", got, want)
	}
	a.body.Reset("")
	if got := a.message(); got != "feat: summary" {
		t.Fatalf("summary only: %q", got)
	}
	sum, body := splitMessage("feat: summary\n\nline one\nline two\n")
	if sum != "feat: summary" || body != "line one\nline two" {
		t.Fatalf("split: %q / %q", sum, body)
	}
	sum, body = splitMessage("only summary\n")
	if sum != "only summary" || body != "" {
		t.Fatalf("split one line: %q / %q", sum, body)
	}
}

// git-cola's arrangement: commit above diff on the left, status on the right.
func TestLayoutLeftColumn(t *testing.T) {
	dir := newRepo(t)
	r := NewRoot(dir)
	tt := ui.NewTester(r.View, 1200, 800)
	tt.Frame()
	summary, ok := tt.Find("提交摘要")
	if !ok {
		t.Fatalf("summary field missing: %v", tt.Texts())
	}
	status, ok := tt.Find("状态")
	if !ok {
		t.Fatalf("status title missing: %v", tt.Texts())
	}
	diff, ok := tt.Find("差异")
	if !ok {
		t.Fatalf("diff title missing: %v", tt.Texts())
	}
	if summary.X >= status.X {
		t.Fatalf("commit must be left of status: summary=%v status=%v", summary, status)
	}
	if diff.Y <= summary.Y {
		t.Fatalf("diff must be below commit: summary=%v diff=%v", summary, diff)
	}
	if diff.X >= status.X {
		t.Fatalf("diff must be left of status: diff=%v status=%v", diff, status)
	}
}

// Opening a repository with a conflicted merge starts from git's merge
// message instead of an empty or personal one.
func TestMergeMessageOnOpen(t *testing.T) {
	dir := newConflictRepo(t)

	r := NewRoot(dir)
	defer r.stopWatch()
	if !strings.Contains(r.summary, "Merge branch 'side'") {
		t.Fatalf("summary: %q", r.summary)
	}
	if strings.Contains(r.body.String(), "# Conflicts") {
		t.Fatalf("body kept conflict comments: %q", r.body.String())
	}
}
