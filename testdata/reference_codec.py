"""hatake-icon 形式のデコード／エンコード

レイアウト（全695バイト）:
  0       : バージョン (0x01)
  1-2     : 幅, 高さ (32, 32)
  3-50    : パレット RGB x 16
  51-178  : 透過マスク 1bit/px（1行4バイト、下位ビットが左）
  179-690 : ピクセル 4bit/px（1行16バイト、下位ニブルが左）
  691-694 : チェックサム = 0-690 の FNV-1a 32bit（リトルエンディアン）
画像は180度回転した状態で保存されている。
"""
import base64

PREFIX = "hatake-icon:"


def fnv1a32(data: bytes) -> int:
    h = 0x811C9DC5
    for c in data:
        h = ((h ^ c) * 0x01000193) & 0xFFFFFFFF
    return h


def decode(s: str):
    b = base64.b64decode(s.strip().removeprefix(PREFIX))
    if len(b) == 698 and b[179:182] == b"\0\0\0":  # 3バイト余分な古いデータ（人参）
        b = b[:179] + b[182:]
    body, tail = b[:-4], b[-4:]
    ok = fnv1a32(body) == int.from_bytes(tail, "little")
    pal = [tuple(b[3 + i * 3:6 + i * 3]) for i in range(16)]
    mask, pix = b[51:179], b[179:691]
    grid = []
    for y in range(32):
        row = []
        for x in range(32):
            v = pix[y * 16 + x // 2]
            i = (v & 15) if x % 2 == 0 else v >> 4
            on = mask[y * 4 + x // 8] >> (x % 8) & 1
            row.append(i if on else None)
        grid.append(row)
    grid = [r[::-1] for r in grid[::-1]]  # 180度回転して正しい向きへ
    return pal, grid, ok


def encode(pal, grid) -> str:
    """grid: 32x32 の2次元リスト。値はパレット番号(0-15) か None(透過)"""
    grid = [r[::-1] for r in grid[::-1]]
    out = bytearray([1, 32, 32])
    for c in pal:
        out += bytes(c)
    mask, pix = bytearray(128), bytearray(512)
    for y in range(32):
        for x in range(32):
            i = grid[y][x]
            if i is None:
                continue
            mask[y * 4 + x // 8] |= 1 << (x % 8)
            pix[y * 16 + x // 2] |= (i & 15) << (0 if x % 2 == 0 else 4)
    out += mask + pix
    out += fnv1a32(bytes(out)).to_bytes(4, "little")
    return PREFIX + base64.b64encode(bytes(out)).decode()


def to_png(pal, grid, path, scale=10):
    from PIL import Image
    im = Image.new("RGBA", (32, 32), (0, 0, 0, 0))
    for y, r in enumerate(grid):
        for x, i in enumerate(r):
            if i is not None:
                im.putpixel((x, y), pal[i] + (255,))
    im.resize((32 * scale, 32 * scale), Image.NEAREST).save(path)
