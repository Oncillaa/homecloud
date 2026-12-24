//go:build !windows

package main

import "errors"

func panelPhysical() (map[int]bool, error) { return nil, nil }
func panelPick() (string, error) {
	return "", errors.New("Выбор через Проводник доступен на Windows. Вставь путь вручную.")
}
func panelFixedDrive(string) error { return nil }
