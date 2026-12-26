package main

import (
	"os"
	"syscall"
)

func inheritOwner(root, dir *os.Root, files []string) error {
	info, err := root.Stat(".")
	if err != nil {
		return err
	}
	owner := info.Sys().(*syscall.Stat_t)
	for _, file := range append(files, ".") {
		if err := dir.Chown(file, int(owner.Uid), int(owner.Gid)); err != nil {
			return err
		}
	}
	return nil
}
