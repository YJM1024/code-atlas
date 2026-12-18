package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Backups contain the atomic state image only. They are private and must be
// transferred through a trusted channel. This checksum detects corruption,
// it is not a signature from a trusted operator.
type backupFile struct {
	Format   string `json:"format"`
	Digest   string `json:"sha256"`
	Snapshot db     `json:"snapshot"`
}

func readStrict(path string, out any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	decoder := json.NewDecoder(f)
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(out); err != nil {
		return err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return invalid("只能包含一份快照")
	}
	return nil
}
func checkImage(d db) error {
	if d.Format != 2 || d.Requests == nil || d.State.Repositories == nil {
		return invalid("工作区格式不兼容")
	}
	for _, c := range d.State.Checks {
		if c == nil {
			return invalid("无效检查记录")
		}
	}
	for _, sc := range d.State.Scenarios {
		if sc == nil || d.State.env(sc.Env) == nil || len(sc.Nodes) == 0 || sc.Versions == nil {
			return invalid("场景缺失或绑定无效")
		}
		for _, f := range sc.Facts {
			if digest(f) != f.Digest {
				return invalid("事实摘要不匹配 " + f.ID)
			}
		}
		if sc.Candidate != "" && sc.fact(sc.Candidate) == nil {
			return invalid("候选引用无效")
		}
		if len(sc.Approvals) != len(sc.Published) {
			return invalid("发布记录缺少审批")
		}
		base := ""
		for i, a := range sc.Approvals {
			f := sc.fact(a.Fact)
			if f == nil || a.Actor != "owner" || f.ID != sc.Published[i] || a.Digest != f.Digest || len(f.Issues) > 0 || f.Base != base || checkReview(*f, a.Reviewed) != nil {
				return invalid("发布链或审批摘要无效")
			}
			base = f.ID
		}
		if sc.Baseline != base {
			return invalid("当前基线与发布记录不符")
		}
	}
	return nil
}

// Backup is safe during operation: state.json is always atomically replaced.
func Backup(dir, path string) (string, error) {
	var d db
	if err := readStrict(filepath.Join(dir, "state.json"), &d); err != nil {
		return "", err
	}
	if err := checkImage(d); err != nil {
		return "", err
	}
	sum := hash(d)
	f, err := os.CreateTemp(filepath.Dir(path), ".atlas-backup-")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(backupFile{"atlas-2", sum, d}); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return "", err
	}
	// Publish only a complete file, without replacing an existing destination.
	if err = os.Link(f.Name(), path); err != nil {
		return "", err
	}
	return sum, nil
}

func Restore(path, dir string) (string, error) {
	var image backupFile
	if err := readStrict(path, &image); err != nil {
		return "", err
	}
	if image.Format != "atlas-2" || !bytes.Equal([]byte(image.Digest), []byte(hash(image.Snapshot))) {
		return "", invalid("备份版本或摘要错误")
	}
	d := image.Snapshot
	if err := checkImage(d); err != nil {
		return "", err
	}
	for _, sc := range d.State.Scenarios {
		if sc.Interval != 0 {
			sc.Interval = 0
			sc.Next = ""
			sc.Revision++
			d.State.event(sc.ID, "备份已恢复，复核权限和输入后可重启监控")
		}
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return "", fmt.Errorf("必须恢复到全新目录 %w", err)
	}
	if err := (&Store{root: dir}).save(d); err != nil {
		return "", err
	}
	return image.Digest, nil
}
