//go:build windows

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func panelPS(timeout time.Duration, script string) (string, error) {
	exe := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-NoLogo", "-NoProfile", "-STA", "-Command", "$ErrorActionPreference='Stop';[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false);"+script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, e := cmd.Output()
	return strings.TrimSpace(string(b)), e
}
func panelPhysical() (map[int]bool, error) {
	raw, e := panelPS(12*time.Second, `Get-NetAdapter -Physical | Where-Object { $_.Status -eq 'Up' -and (($_.ifType -in 6,71) -or ($_.InterfaceType -in 6,71) -or ([string]$_.MediaType -in '802.3','Native 802.11','Wireless LAN')) } | ForEach-Object { [int]$_.ifIndex }`)
	if e != nil {
		return nil, errors.New("Не удалось получить физические сетевые адаптеры Windows. Проверь подключение к роутеру и обнови список.")
	}
	m := map[int]bool{}
	for _, v := range strings.Fields(raw) {
		i, e := strconv.Atoi(v)
		if e == nil && i > 0 {
			m[i] = true
		}
	}
	return m, nil
}
func panelPick() (string, error) {
	s, e := panelPS(4*time.Minute, `Add-Type -AssemblyName System.Windows.Forms;$f=New-Object Windows.Forms.FolderBrowserDialog;$f.Description='Выберите отдельную локальную папку для телефона';$f.ShowNewFolderButton=$true;$o=New-Object Windows.Forms.Form;$o.TopMost=$true;try{if($f.ShowDialog($o) -eq [Windows.Forms.DialogResult]::OK){[Console]::Write($f.SelectedPath)}}finally{$o.Dispose();$f.Dispose()}`)
	if e != nil {
		return "", errors.New("Не удалось открыть выбор папки. Вставь полный путь в поле вручную.")
	}
	return s, nil
}
func panelFixedDrive(p string) error {
	root := filepath.VolumeName(p) + `\`
	wide, e := syscall.UTF16PtrFromString(root)
	if e != nil {
		return errors.New("Некорректный диск.")
	}
	r, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(wide)))
	if r != 2 && r != 3 {
		return errors.New("Выбери папку на локальном диске или USB, не сетевой ресурс.")
	}
	return nil
}
