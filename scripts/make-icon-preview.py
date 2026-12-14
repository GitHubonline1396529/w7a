"""Build a preview sheet for the w7a icon on dark and light backgrounds."""

from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

ROOT = Path(__file__).resolve().parents[1]
ICON_DIR = ROOT / "images" / "icon"
OUT = ICON_DIR / "preview.png"

W, H = 980, 440
FONT_REG = "C:/Windows/Fonts/segoeui.ttf"
FONT_BOLD = "C:/Windows/Fonts/segoeuib.ttf"


def font(path: str, size: int):
    try:
        return ImageFont.truetype(path, size)
    except OSError:
        return ImageFont.load_default()


F12 = font(FONT_REG, 12)
F13 = font(FONT_REG, 13)
F14 = font(FONT_REG, 14)
F16 = font(FONT_REG, 16)
F18 = font(FONT_REG, 18)
F46 = font(FONT_BOLD, 46)


def icon(size: int) -> Image.Image:
    return Image.open(ICON_DIR / f"w7a-{size}.png").convert("RGBA")


def paste(base: Image.Image, size: int, x: int, y: int) -> None:
    img = icon(size)
    base.paste(img, (x, y), img)


def gradient(size, top, bottom) -> Image.Image:
    img = Image.new("RGB", size)
    d = ImageDraw.Draw(img)
    for y in range(size[1]):
        t = y / max(size[1] - 1, 1)
        color = tuple(round(a + (b - a) * t) for a, b in zip(top, bottom))
        d.line((0, y, size[0], y), fill=color)
    return img


def main() -> None:
    canvas = Image.new("RGB", (W, H), "#191C21")
    canvas.paste(gradient((560, H), (38, 44, 54), (17, 20, 26)), (0, 0))
    canvas.paste(gradient((W - 560, H), (248, 249, 251), (226, 230, 236)), (560, 0))
    d = ImageDraw.Draw(canvas)

    d.text((24, 18), "w7a  /  Windows 7 Aero icon", font=F13, fill="#8FA6BC")

    # Hero
    paste(canvas, 256, 24, 52)
    d.text((308, 88), "w7a", font=F46, fill="#F4FBFF")
    d.text((310, 150), "AI Agent for Windows 7", font=F18, fill="#A9CCE4")
    d.text((310, 180), "Aero glass orb + terminal prompt", font=F14, fill="#7E94A8")
    d.text((310, 206), "upper-left highlight  ·  lower blue glow", font=F13, fill="#6C8095")

    # Size strip on dark
    d.text((24, 330), "native sizes", font=F12, fill="#7B90A4")
    x = 24
    for size in (64, 48, 32, 24, 16):
        paste(canvas, size, x, 350)
        d.text((x, 414), str(size), font=F12, fill="#8FA6BC")
        x += size + 28

    # Light panel
    d.text((584, 18), "on light background", font=F13, fill="#6B7280")
    paste(canvas, 128, 584, 52)
    paste(canvas, 64, 736, 52)
    paste(canvas, 48, 824, 52)
    paste(canvas, 32, 888, 52)
    paste(canvas, 24, 936, 52)

    # Magnified small icons
    big16 = icon(16).resize((128, 128), Image.NEAREST)
    canvas.paste(big16, (584, 222), big16)
    big32 = icon(32).resize((128, 128), Image.NEAREST)
    canvas.paste(big32, (736, 222), big32)
    d.text((584, 358), "16 px  ×8", font=F12, fill="#6B7280")
    d.text((736, 358), "32 px  ×4", font=F12, fill="#6B7280")

    d.text((584, 404), "frames: 16 24 32 48 64 128 256", font=F12, fill="#6B7280")
    d.text((584, 420), "ICO: BMP 16-64, PNG 128/256", font=F12, fill="#6B7280")

    tmp = OUT.with_name("preview.tmp.png")
    canvas.save(tmp)
    tmp.replace(OUT)
    print(f"wrote {OUT.relative_to(ROOT)}")


if __name__ == "__main__":
    main()
