package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
)

const receipt = ".galcompat-v1.json"

type state int

const (
	clean state = iota
	installed
	incomplete
	manual
)

func target(dir, name string) string {
	if name == sxs || name == mfc {
		return filepath.Join(dir, name)
	}
	return filepath.Join(dir, mfc, name)
}

// Record file identities before moving the payload, so an interrupted install
// can be undone without taking ownership of existing or replacement files.
func identity(path string, dir bool) (string, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	a, err := windows.GetFileAttributes(p)
	if err != nil {
		return "", err
	}
	if a&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || (a&windows.FILE_ATTRIBUTE_DIRECTORY != 0) != dir {
		return "", fmt.Errorf("不支持链接或类型不符的路径 %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var info windows.ByHandleFileInformation
	if err = windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x-%x-%x", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow), nil
}

func checkGame(dir string) error {
	if _, err := identity(dir, true); err != nil {
		return err
	}
	p := filepath.Join(dir, launcher)
	if _, err := identity(p, false); err != nil {
		return err
	}
	return verify(p, launcherHash)
}

func inspect(dir string) (state, error) {
	folder, e := identity(target(dir, mfc), true)
	if os.IsNotExist(e) {
		if _, err := os.Lstat(target(dir, sxs)); os.IsNotExist(err) {
			return clean, nil
		}
		return clean, errors.New("已有 sxs.dll 或无法读取，已保留原文件")
	}
	if e != nil {
		return clean, e
	}
	ids := map[string]string{}
	marker := target(dir, receipt)
	_, e = identity(marker, false)
	owned := !os.IsNotExist(e)
	if owned {
		if e != nil {
			return clean, e
		}
		b, err := os.ReadFile(marker)
		if err != nil {
			return clean, err
		}
		if json.Unmarshal(b, &ids) != nil || ids[mfc] != folder {
			return clean, errors.New("修复记录和目录不匹配")
		}
	}
	missing := false
	for n, h := range hashes {
		path := target(dir, n)
		id, err := identity(path, false)
		if os.IsNotExist(err) && owned {
			missing = true
			continue
		}
		if err != nil {
			return clean, err
		}
		if owned && id != ids[n] {
			return clean, fmt.Errorf("%s 已被替换，保留现状", n)
		}
		if err = verify(path, h); err != nil {
			return clean, err
		}
	}
	if !owned {
		return manual, nil
	}
	if missing {
		return incomplete, nil
	}
	return installed, nil
}

func moveNew(src, dst string) error {
	return windows.MoveFile(windows.StringToUTF16Ptr(src), windows.StringToUTF16Ptr(dst))
}

func install(dir string, build func(string) error) error {
	st, err := inspect(dir)
	if err != nil {
		return err
	}
	if st != clean {
		return errors.New("已有修复文件，请重新检测")
	}
	stage, err := os.MkdirTemp(dir, ".galcompat-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err = build(stage); err != nil {
		return err
	}
	ids := map[string]string{}
	if ids[mfc], err = identity(target(stage, mfc), true); err != nil {
		return err
	}
	for n, h := range hashes {
		path := target(stage, n)
		if ids[n], err = identity(path, false); err != nil {
			return err
		}
		if err = verify(path, h); err != nil {
			return err
		}
	}
	b, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	if err = os.WriteFile(target(stage, receipt), b, 0600); err != nil {
		return err
	}
	if err = moveNew(target(stage, mfc), target(dir, mfc)); err != nil {
		return err
	}
	if err = moveNew(target(stage, sxs), target(dir, sxs)); err != nil {
		return errors.Join(err, moveNew(target(dir, mfc), target(stage, mfc)))
	}
	return nil
}

func restore(dir string) error {
	st, err := inspect(dir)
	if err != nil {
		return err
	}
	if st != installed && st != incomplete {
		return errors.New("没有本工具的安装记录")
	}
	remove := func(n string) error {
		p := target(dir, n)
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err = remove(sxs); err != nil {
		return err
	}
	for n := range hashes {
		if n != sxs {
			if err = remove(n); err != nil {
				return err
			}
		}
	}
	if err = remove(receipt); err != nil {
		return err
	}
	entries, err := os.ReadDir(target(dir, mfc))
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return os.Remove(target(dir, mfc))
	}
	return nil
}
