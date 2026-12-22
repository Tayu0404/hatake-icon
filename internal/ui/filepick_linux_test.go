//go:build linux && !android

package ui

import (
	"bufio"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/driver"
	"github.com/godbus/dbus/v5"
)

func TestPathFromFileURI(t *testing.T) {
	got, err := pathFromFileURI("file:///home/a/%E7%B5%B5+%20%231%25.png")
	if err != nil || got != "/home/a/絵+ #1%.png" {
		t.Errorf("%q %v", got, err)
	}
	if _, err := pathFromFileURI("smb://host/a.png"); err == nil {
		t.Error("ローカル以外が通りました")
	}
}

// fakePortal は xdg-desktop-portal の代わり。
type fakePortal struct {
	conn   *dbus.Conn
	status uint32
	uris   []string
	parent string
	saved  bool
	opts   map[string]dbus.Variant
}

func (p *fakePortal) SaveFile(sender dbus.Sender, parent, title string, opts map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	p.saved = true
	return p.OpenFile(sender, parent, title, opts)
}

func (p *fakePortal) OpenFile(sender dbus.Sender, parent, _ string, opts map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	p.parent, p.opts = parent, opts
	name := strings.ReplaceAll(strings.TrimPrefix(string(sender), ":"), ".", "_")
	path := dbus.ObjectPath(portalPath + "/request/" + name + "/" + opts["handle_token"].Value().(string))
	res := map[string]dbus.Variant{}
	if p.uris != nil {
		res["uris"] = dbus.MakeVariant(p.uris)
	}
	// 呼び出しの返事より先に応答しても受け取れること
	if err := p.conn.Emit(path, portalRequest+".Response", p.status, res); err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return path, nil
}

// テスト専用の D-Bus を立てる。利用者のデスクトップには触れない。
func startBus(t *testing.T) {
	t.Helper()
	bin, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("dbus-daemon がありません")
	}
	cmd := exec.Command(bin, "--session", "--nofork", "--print-address")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	addr, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Skipf("dbus-daemon を起動できません: %v", err)
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", strings.TrimSpace(addr))
}

func TestPortal(t *testing.T) {
	startBus(t)
	run := func(ctx any, req fileRequest) (string, error) {
		t.Helper()
		type result struct {
			path string
			err  error
		}
		ch := make(chan result, 1)
		go func() { p, err := nativeFileDialog(ctx, req); ch <- result{p, err} }()
		select {
		case r := <-ch:
			return r.path, r.err
		case <-time.After(5 * time.Second):
			t.Fatal("応答を受け取れません")
			return "", nil
		}
	}

	open := func(ctx any, dir string) (string, error) {
		t.Helper()
		return run(ctx, fileRequest{kind: imageKind, title: imageKind.title, dir: dir})
	}

	// ポータルが無ければ、内蔵のダイアログに切り替えるためのエラーになる
	if _, err := open(nil, ""); !errors.Is(err, errNoNativeDialog) {
		t.Fatalf("ポータルなし: %v", err)
	}

	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	p := &fakePortal{conn: conn, uris: []string{"file:///home/a/%E7%B5%B5+%231.png"}}
	if err := conn.Export(p, portalPath, "org.freedesktop.portal.FileChooser"); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.RequestName(portalDest, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}

	got, err := open(driver.X11WindowContext{WindowHandle: 0x1234}, "/home/a")
	if err != nil || got != "/home/a/絵+#1.png" {
		t.Errorf("選択: %q %v", got, err)
	}
	if p.parent != "x11:1234" {
		t.Errorf("parent = %q", p.parent)
	}
	// ポータルの仕様どおりの型で渡していること（受信側では構造体の型が失われるので、送る型で見る）
	if sig := dbus.SignatureOf([]portalFilter{}).String(); sig != "a(sa(us))" {
		t.Errorf("filters の型 = %s", sig)
	}
	var filters []portalFilter
	if err := dbus.Store([]any{p.opts["filters"].Value()}, &filters); err != nil {
		t.Fatal(err)
	}
	if len(filters) != 2 || filters[0].Name != "画像" || filters[0].Rules[0] != (portalRule{0, "*.png"}) || filters[0].Rules[1] != (portalRule{0, "*.PNG"}) {
		t.Errorf("filters = %v", filters)
	}
	if dir, _ := p.opts["current_folder"].Value().([]byte); string(dir) != "/home/a\x00" {
		t.Errorf("current_folder = %q", dir)
	}

	if p.saved {
		t.Error("開くときに SaveFile が呼ばれました")
	}
	got, err = run(nil, fileRequest{kind: pngKind, title: "PNG を書き出す", save: true, name: "絵@2x.png"})
	if err != nil || got != "/home/a/絵+#1.png" || !p.saved {
		t.Errorf("保存: %q %v saved=%v", got, err, p.saved)
	}
	if name, _ := p.opts["current_name"].Value().(string); name != "絵@2x.png" {
		t.Errorf("current_name = %q", name)
	}

	p.status, p.uris = 1, nil
	if got, err := open(nil, ""); got != "" || err != nil {
		t.Errorf("キャンセル: %q %v", got, err)
	}
	p.status = 2
	if _, err := open(nil, ""); !errors.Is(err, errNoNativeDialog) {
		t.Errorf("異常終了: %v", err)
	}
}
