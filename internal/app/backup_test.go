package app

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestIsolatedRecovery(t *testing.T) {
	s := startTest(t, fake())
	create(t, s)
	f := produce(t, s)
	must(t, s, Action{Op: "approve", Digest: f.Digest})
	must(t, s, Action{Op: "monitor", Interval: 86400})
	dir := t.TempDir()
	file := filepath.Join(dir, "backup")
	checksum, err := Backup(s.root, file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Backup(s.root, file); err == nil {
		t.Fatal("覆盖了备份")
	}
	b, err := os.ReadFile(file)
	if err != nil || bytes.Contains(b, []byte(s.owner)) {
		t.Fatal("备份泄漏密钥")
	}
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("备份权限不当")
	}
	if _, err := Restore(file, s.root); err == nil {
		t.Fatal("覆盖了工作区")
	}
	restored := filepath.Join(dir, "fresh")
	got, err := Restore(file, restored)
	if err != nil || got != checksum {
		t.Fatal(err)
	}
	other, err := Open(restored, fake())
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	sc := other.State(0).Scenarios[0]
	if other.owner == s.owner || sc.Interval != 0 || sc.Baseline != f.ID || digest(*sc.fact(f.ID)) != f.Digest || s.State(0).Scenarios[0].Interval == 0 {
		t.Fatal("工作区没有隔离")
	}
	if err := os.WriteFile(file, bytes.Replace(b, []byte(f.Digest), []byte("altered"), 1), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(file, filepath.Join(dir, "bad")); err == nil {
		t.Fatal("错误摘要通过")
	}
	if err := os.WriteFile(filepath.Join(restored, "state.json"), []byte(`{"Format":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Backup(restored, filepath.Join(dir, "incompatible")); err == nil {
		t.Fatal("不兼容数据可导出")
	}
}
