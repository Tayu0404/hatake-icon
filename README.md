# hatake-icon エディタ

`hatake-icon:` で始まる文字列（32×32・16 色のドット絵アイコン）を読み込み、編集し、書き出すデスクトップアプリです。Go + Fyne v2 で書かれています。仕様は [SPEC.md](SPEC.md) にあります。

## ダウンロード

[Releases](https://github.com/Tayu0404/hatake-icon/releases/latest) からダウンロードできます。

- Windows: `hatake-icon-editor_windows_amd64.exe`（インストール不要。ダブルクリックで起動）
- Linux: `hatake-icon-editor_linux_amd64.tar.gz`（`libgl1` などの OpenGL / X11 ランタイムが必要）

## ビルド

Go 1.22 以降と C コンパイラ（cgo）が必要です。

### Linux / WSL（Ubuntu）

```bash
sudo apt install gcc pkg-config libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev
```

```bash
go build -o bin/hatake-icon-editor ./cmd/hatake-icon-editor
```

日本語が □ で表示されるときは、日本語フォントを入れてください（WSL ではよくあります）。

```bash
sudo apt install fonts-noto-cjk
```

### Windows

[MSYS2](https://www.msys2.org/) などで `gcc` を入れて PATH を通したうえで:

```bash
go build -ldflags "-H=windowsgui" -o hatake-icon-editor.exe ./cmd/hatake-icon-editor
```

WSL から Windows 用の exe を作る場合:

```bash
sudo apt install gcc-mingw-w64-x86-64
```

```bash
GOOS=windows CGO_ENABLED=1 CC=x86_64-w64-mingw32-gcc go build -ldflags "-H=windowsgui" -o hatake-icon-editor.exe ./cmd/hatake-icon-editor
```

### テスト

```bash
go test ./internal/icon/ ./internal/editor/
```

形式の読み書きと編集ロジックのテストは GUI ライブラリなしで通ります。`go test ./...` は画面のテスト（Fyne のテスト用ドライバ）も含むので、上の開発用パッケージが必要です。

## 起動

```bash
./bin/hatake-icon-editor            # 新規
./bin/hatake-icon-editor icon.txt   # ファイルを開いて起動
```

## 使い方

ファイルを開くときや保存するときは OS 標準のダイアログが出ます。Linux では `xdg-desktop-portal` と、デスクトップ環境に合うバックエンド（`xdg-desktop-portal-gtk` など）が必要です。無い場合はアプリ内蔵のダイアログ（画像のプレビューなし）になります。

| 操作 | 方法 |
|---|---|
| ペン / 消しゴム / 塗りつぶし / スポイト | 左のボタン、または B / E / G / I |
| 消す | ペン使用中に右クリック |
| 元に戻す / やり直し | Ctrl+Z / Ctrl+Y（Ctrl+Shift+Z）。100 段まで。1 回のドラッグが 1 段 |
| 描画色を選ぶ | 右のパレットをクリック |
| 色を編集 | パレットをダブルクリック（または右クリック）、「色を編集…」、または 16 進数を入力して「適用」 |
| ゲームから持ってくる | 文字列をコピーしてから「貼り付けて読み込む」。下の欄に貼り付けて「この文字列を読み込む」でも可 |
| ゲームへ渡す | 「文字列をコピー」してゲームに貼り付け |
| 保存 / 開く | `.txt`（文字列 1 行）。Ctrl+S / Ctrl+O。ウィンドウへのドラッグ＆ドロップでも開けます |
| PNG 書き出し | 倍率 1 / 2 / 4 / 8 / 16 を選択。透過部分はアルファ 0 |
| 画像の取り込み | PNG / JPEG / GIF / WebP / BMP。「画像 取り込み…」で選ぶか、ウィンドウにドロップ。大きさ（縮小か中央切り抜き）と減色方法（今のパレットに合わせる／番号 0〜6 を作り直す）を選び、プレビューを見て確定。取り込み後も「元に戻す」で取り消せます |

パレット番号 7〜15 は、ゲームが出力したサンプルで共通だった色です。これを変えると注意が表示されます（ゲームで読み込めるかは未確認）。「共通色に戻す」で元に戻せます。

## 構成

```
cmd/hatake-icon-editor/   エントリポイント
internal/icon/            形式の読み書き・PNG 入出力・減色（UI 非依存）
internal/editor/          編集状態・ツール・Undo 履歴（UI 非依存）
internal/ui/              Fyne の画面
testdata/                 テストデータ
```

## ライセンス

[MIT License](LICENSE)

配布バイナリに含まれるサードパーティ製ソフトウェア（Fyne、GLFW、Go 標準ライブラリ、Windows 版の mingw-w64 ランタイムなど）のライセンスは [THIRD_PARTY_LICENSES.txt](THIRD_PARTY_LICENSES.txt) にまとめています。依存を更新したら、ビルドしたバイナリを渡して作り直してください。

```bash
python3 scripts/gen_third_party_licenses.py --mingw-copyright /usr/share/doc/mingw-w64-common/copyright bin/hatake-icon-editor.exe bin/hatake-icon-editor > THIRD_PARTY_LICENSES.txt
```
