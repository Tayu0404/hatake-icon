#!/usr/bin/env python3
"""配布バイナリに含まれるサードパーティのライセンス文を 1 つのファイルにまとめる。

使い方:
    python3 scripts/gen_third_party_licenses.py \
        --mingw-copyright /usr/share/doc/mingw-w64-common/copyright \
        BINARY [BINARY ...] > THIRD_PARTY_LICENSES.txt

- 各 BINARY に埋め込まれた Go モジュールの一覧（`go version -m`）から依存を調べ、
  モジュールキャッシュにあるライセンスファイルを集める。
- Go 本体（標準ライブラリとランタイム）のライセンスも入れる。
- --mingw-copyright を渡すと、Windows 版に静的リンクされる mingw-w64 CRT の
  ライセンスを Debian の copyright ファイルから抜き出して入れる。
"""
import argparse
import json
import os
import re
import subprocess
import sys

LICENSE_RE = re.compile(r"^(LICEN[CS]E|COPYING|NOTICE|OFL)([._-].*)?$", re.IGNORECASE)
SKIP_DIRS = {"testdata", "cmd", "example", "examples", "_examples", ".git"}


def run(*args):
    return subprocess.run(args, check=True, capture_output=True, text=True).stdout


def deps(binaries):
    mods = {}
    for b in binaries:
        for line in run("go", "version", "-m", b).splitlines():
            f = line.split()
            if f and f[0] == "dep":
                mods[f[1]] = f[2]
            elif f and f[0] == "=>":  # replace
                mods[f[1]] = f[2]
    return sorted(mods.items())


def module_dir(path, version):
    out = run("go", "mod", "download", "-json", f"{path}@{version}")
    return json.loads(out)["Dir"]


def license_files(root):
    found = []
    for d, dirs, files in os.walk(root):
        dirs[:] = sorted(x for x in dirs if x not in SKIP_DIRS)
        for name in sorted(files):
            if LICENSE_RE.match(name):
                found.append(os.path.join(d, name))
    # ルートのものを先に
    found.sort(key=lambda p: (os.path.dirname(p) != root, p))
    return found


def read(p):
    with open(p, encoding="utf-8", errors="replace") as f:
        return f.read().strip("\n")


def mingw_section(copyright_path):
    """Debian copyright から、リンクされる部分（Files: * と mingw-w64-crt/*）と
    そこで参照されているライセンス本文だけを抜き出す。"""
    text = read(copyright_path)
    paras = [p for p in re.split(r"\n\s*\n", text) if p.strip()]
    keep, used, bodies = [], set(), {}
    for p in paras:
        m = re.match(r"Files:\s*(.*)", p)
        if m:
            files = m.group(1).split()
            # profile/* は -pg でビルドしたときだけリンクされるので除く
            crt = [f for f in files if f.startswith("mingw-w64-crt/") and not f.startswith("mingw-w64-crt/profile/")]
            if files == ["*"] or crt:
                keep.append(p)
                lm = re.search(r"^License:\s*(.+)$", p, re.MULTILINE)
                if lm:
                    for name in re.split(r"\s+(?:and|or)\s+", lm.group(1).strip()):
                        used.add(name.strip())
            continue
        m = re.match(r"License:\s*(\S+)", p)
        if m:
            bodies[m.group(1)] = p
    out = keep + [bodies[n] for n in sorted(used) if n in bodies]
    return "\n\n".join(out)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("binaries", nargs="+")
    ap.add_argument("--mingw-copyright")
    a = ap.parse_args()

    sep = "=" * 78
    w = sys.stdout.write
    w("THIRD-PARTY SOFTWARE NOTICES\n")
    w("hatake-icon-editor の配布バイナリには、以下のサードパーティ製ソフトウェアが含まれています。\n")
    w("The hatake-icon-editor binaries include the following third-party software.\n")
    w("hatake-icon-editor itself is licensed under the MIT License (see LICENSE).\n")

    goroot = run("go", "env", "GOROOT").strip()
    goversion = run("go", "env", "GOVERSION").strip()
    w(f"\n{sep}\nGo standard library and runtime ({goversion})\nhttps://go.dev/\n{sep}\n\n")
    w(read(os.path.join(goroot, "LICENSE")) + "\n")

    for path, version in deps(a.binaries):
        d = module_dir(path, version)
        w(f"\n{sep}\n{path} {version}\n{sep}\n")
        files = license_files(d)
        if not files:
            w("\n(ライセンスファイルが見つかりませんでした)\n")
        for f in files:
            rel = os.path.relpath(f, d)
            w(f"\n--- {rel} ---\n\n{read(f)}\n")

    if a.mingw_copyright:
        w(f"\n{sep}\nmingw-w64 runtime (Windows 版のみ / Windows build only)\n")
        w(f"https://www.mingw-w64.org/\n{sep}\n\n")
        w(mingw_section(a.mingw_copyright) + "\n")
        w(
            "\nlibgcc（Windows 版に静的リンク）は GCC Runtime Library Exception の下で\n"
            "配布されており、表示義務はありませんが参考として記載します。\n"
            "libgcc (statically linked into the Windows build) is covered by the\n"
            "GCC Runtime Library Exception, version 3.1.\n"
        )


if __name__ == "__main__":
    main()
