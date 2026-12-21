//go:build linux

package main

import (
	"sync"

	"github.com/godbus/dbus/v5"
)

// The desktop light or dark mode comes from the XDG settings portal
// (org.freedesktop.appearance color-scheme: 1 dark, 2 light, 0 no
// preference). When the portal is missing or the desktop has no preference,
// the window stays dark.

const (
	portalName  = "org.freedesktop.portal.Desktop"
	portalPath  = "/org/freedesktop/portal/desktop"
	portalIface = "org.freedesktop.portal.Settings"
	appearance  = "org.freedesktop.appearance"
)

// watchOSTheme reads the desktop color scheme and calls onChange when it
// changes. It returns the starting mode and a stop function.
func watchOSTheme(onChange func(dark bool)) (dark bool, stop func()) {
	dark = true
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return dark, func() {}
	}
	var closeOnce sync.Once
	closeConn := func() { closeOnce.Do(func() { conn.Close() }) }
	obj := conn.Object(portalName, portalPath)
	var v dbus.Variant
	if err := obj.Call(portalIface+".Read", 0, appearance, "color-scheme").Store(&v); err != nil {
		closeConn()
		return dark, func() {}
	}
	if n, ok := portalUint(v); ok {
		dark = n != 2
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchObjectPath(portalPath),
		dbus.WithMatchInterface(portalIface),
		dbus.WithMatchMember("SettingChanged"),
	); err != nil {
		closeConn()
		return dark, func() {}
	}
	signals := make(chan *dbus.Signal, 8)
	conn.Signal(signals)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case s, ok := <-signals:
				if !ok {
					return
				}
				if s.Name != portalIface+".SettingChanged" || len(s.Body) < 3 {
					continue
				}
				ns, _ := s.Body[0].(string)
				key, _ := s.Body[1].(string)
				if ns != appearance || key != "color-scheme" {
					continue
				}
				v, _ := s.Body[2].(dbus.Variant)
				n, ok := portalUint(v)
				if !ok {
					continue
				}
				onChange(n != 2)
			}
		}
	}()
	var stopOnce sync.Once
	stop = func() {
		stopOnce.Do(func() {
			close(done)
			closeConn()
		})
	}
	return dark, stop
}

// portalUint unwraps the variant inside the variant that Read returns.
func portalUint(v dbus.Variant) (uint32, bool) {
	if inner, ok := v.Value().(dbus.Variant); ok {
		v = inner
	}
	n, ok := v.Value().(uint32)
	return n, ok
}
