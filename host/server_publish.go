package main

import (
	"errors"
	"io/fs"
	"os"
)

func cloudPublish(root *os.Root, src, dst string) error {
	e := root.Link(src, dst)
	if e == nil || errors.Is(e, fs.ErrExist) || errors.Is(e, fs.ErrNotExist) || errors.Is(e, fs.ErrPermission) {
		return e
	}
	return cloudError{500, "Не удалось безопасно сохранить файл. Выбери папку на диске NTFS с доступом на запись."}
}
