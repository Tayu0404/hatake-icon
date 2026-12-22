//go:build linux && !android

package ui

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"fyne.io/fyne/v2/driver"
	"github.com/godbus/dbus/v5"
)

const (
	portalDest    = "org.freedesktop.portal.Desktop"
	portalPath    = "/org/freedesktop/portal/desktop"
	portalChooser = "org.freedesktop.portal.FileChooser"
	portalRequest = "org.freedesktop.portal.Request"
)

type portalRule struct {
	Type    uint32 // 0 = glob
	Pattern string
}

type portalFilter struct {
	Name  string
	Rules []portalRule
}

// nativeFileDialog は XDG デスクトップポータル経由で、GNOME や KDE などの
// 標準のファイルダイアログ（画像のプレビュー付き）を出す。
//
// Fyne が使う rymdport/portal は、URI を余分にデコードして「+」「#」「%」を含む
// ファイル名を壊し、異常終了の応答で panic するため、D-Bus を直接呼ぶ。
func nativeFileDialog(ctx any, req fileRequest) (string, error) {
	fail := func(err error) (string, error) { return "", fmt.Errorf("%w: %v", errNoNativeDialog, err) }

	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return fail(err)
	}
	defer conn.Close()

	// 応答を取りこぼさないよう、呼び出す前に待ち受けを始める
	var rnd [8]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return fail(err)
	}
	token := "hatake_" + hex.EncodeToString(rnd[:])
	sender := strings.ReplaceAll(strings.TrimPrefix(conn.Names()[0], ":"), ".", "_")
	path := dbus.ObjectPath(portalPath + "/request/" + sender + "/" + token)
	signals := make(chan *dbus.Signal, 8)
	conn.Signal(signals)
	if err := conn.AddMatchSignal(
		dbus.WithMatchObjectPath(path),
		dbus.WithMatchInterface(portalRequest),
		dbus.WithMatchMember("Response"),
	); err != nil {
		return fail(err)
	}

	parent := ""
	if c, ok := ctx.(driver.X11WindowContext); ok && c.WindowHandle != 0 {
		parent = fmt.Sprintf("x11:%x", c.WindowHandle)
	}
	filter := portalFilter{Name: req.kind.name}
	for _, e := range req.kind.exts {
		filter.Rules = append(filter.Rules, portalRule{0, "*" + e}, portalRule{0, "*" + strings.ToUpper(e)})
	}
	filters := []portalFilter{filter}
	if !req.save {
		filters = append(filters, portalFilter{"すべてのファイル", []portalRule{{0, "*"}}})
	}
	opts := map[string]dbus.Variant{
		"handle_token":   dbus.MakeVariant(token),
		"modal":          dbus.MakeVariant(true),
		"filters":        dbus.MakeVariant(filters),
		"current_filter": dbus.MakeVariant(filter),
	}
	method := portalChooser + ".OpenFile"
	if req.save {
		method = portalChooser + ".SaveFile"
		opts["current_name"] = dbus.MakeVariant(req.name)
	}
	if req.dir != "" {
		opts["current_folder"] = dbus.MakeVariant(append([]byte(req.dir), 0))
	}
	var handle dbus.ObjectPath
	if err := conn.Object(portalDest, portalPath).Call(method, 0, parent, req.title, opts).Store(&handle); err != nil {
		return fail(err)
	}

	for s := range signals {
		if s.Name != portalRequest+".Response" || (s.Path != path && s.Path != handle) {
			continue
		}
		return portalResult(s.Body)
	}
	return fail(errors.New("D-Bus の接続が切れました"))
}

// portalResult は Response シグナルの中身から、選ばれたファイルのパスを取り出す。
func portalResult(body []any) (string, error) {
	var status uint32
	var results map[string]dbus.Variant
	if err := dbus.Store(body, &status, &results); err != nil {
		return "", fmt.Errorf("%w: %v", errNoNativeDialog, err)
	}
	switch status {
	case 0:
	case 1:
		return "", nil // キャンセル
	default:
		return "", fmt.Errorf("%w: ダイアログが異常終了しました", errNoNativeDialog)
	}
	uris, _ := results["uris"].Value().([]string)
	if len(uris) == 0 {
		return "", nil
	}
	return pathFromFileURI(uris[0])
}

func pathFromFileURI(s string) (string, error) {
	u, err := url.Parse(s)
	if err != nil {
		return "", err
	}
	if u.Scheme != "file" || u.Path == "" {
		return "", fmt.Errorf("ローカルのファイルではありません: %s", s)
	}
	return u.Path, nil
}
