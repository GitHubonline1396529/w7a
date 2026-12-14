"""Pack the hand-tuned w7a PNGs into a Windows 7 compatible multi-size ICO.

16-64 px use uncompressed 32-bit BMP frames (best compatibility);
128 and 256 px use PNG-compressed frames (Vista/7 shell support).

Run after scripts/make-icon.cjs.
"""

import struct
from pathlib import Path

from PIL import Image

ROOT = Path(__file__).resolve().parents[1]
ICON_DIR = ROOT / "images" / "icon"
SIZES = (16, 24, 32, 48, 64, 128, 256)


def png_frame(size: int) -> bytes:
    return (ICON_DIR / f"w7a-{size}.png").read_bytes()


def bmp_frame(size: int) -> bytes:
    img = Image.open(ICON_DIR / f"w7a-{size}.png").convert("RGBA")
    if img.size != (size, size):
        img = img.resize((size, size), Image.LANCZOS)

    pixels = img.load()
    header = struct.pack(
        "<IiiHHIIiiII",
        40,          # biSize
        size,        # biWidth
        size * 2,    # biHeight: XOR bitmap + AND mask
        1,           # biPlanes
        32,          # biBitCount
        0,           # biCompression = BI_RGB
        size * size * 4,
        0, 0, 0, 0,
    )

    xor_bitmap = bytearray()
    for y in range(size - 1, -1, -1):
        for x in range(size):
            r, g, b, a = pixels[x, y]
            xor_bitmap += bytes((b, g, r, a))

    # 1-bit AND mask, rows padded to 4 bytes. Legacy modes use this mask
    # for transparency; 32-bit alpha modes use the XOR alpha channel.
    mask_stride = ((size + 31) // 32) * 4
    and_mask = bytearray(mask_stride * size)
    for y in range(size):
        row = (size - 1 - y) * mask_stride
        for x in range(size):
            if pixels[x, y][3] < 128:
                and_mask[row + x // 8] |= 0x80 >> (x % 8)

    return header + bytes(xor_bitmap) + bytes(and_mask)


def main() -> None:
    frames = []
    for size in SIZES:
        data = bmp_frame(size) if size <= 64 else png_frame(size)
        frames.append((size, data))

    count = len(frames)
    offset = 6 + 16 * count
    out = bytearray(struct.pack("<HHH", 0, 1, count))

    for size, data in frames:
        dim = 0 if size == 256 else size
        out += struct.pack("<BBBBHHII", dim, dim, 0, 0, 1, 32, len(data), offset)
        offset += len(data)

    for _, data in frames:
        out += data

    ico_path = ICON_DIR / "w7a.ico"
    temp_path = ICON_DIR / "w7a.ico.tmp"
    temp_path.write_bytes(out)
    temp_path.replace(ico_path)

    # Sanity check: Pillow should see every embedded size.
    with Image.open(ico_path) as im:
        seen = tuple(sorted(im.ico.sizes()))
    expected = tuple((s, s) for s in SIZES)
    if seen != expected:
        raise SystemExit(f"ICO size mismatch: {seen} != {expected}")

    print(f"wrote {ico_path.relative_to(ROOT)} ({len(out)} bytes)")
    print("frames:", ", ".join(f"{s}x{s}" for s in SIZES))


if __name__ == "__main__":
    main()
