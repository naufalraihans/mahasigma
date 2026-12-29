#!/usr/bin/env python3
"""Generate Mahasigma brand assets from the master mark.

One-shot script, run manually via `make fe-brand`. Requires Python 3 + Pillow.
It is intentionally not imported by the app and not part of any build step.

Input:
    static/brand/mahasigma-mark-master.png   (RGBA, original padded master)

Outputs (relative to --out, default `static`):
    brand/mahasigma-mark-512.png          full-color mark, square transparent canvas
    brand/mahasigma-mark-mono-light.png   mono variant (not used by header/footer)
    brand/mahasigma-mark-mono-dark.png    mono variant (not used by header/footer)
    favicon.svg                           full-color mark as data URI PNG (32x32)
    icon-32x32.png                        full-color mark, 32x32 transparent
    apple-icon.png                        full-color mark on opaque surface, 180x180
    images/og-image.png                   full-color mark, 1200x630
"""

from __future__ import annotations

import argparse
import base64
import io
from pathlib import Path

from PIL import Image, ImageChops, ImageDraw, ImageFont

PRIMARY = (18, 93, 114)  # #125d72
SECONDARY = (20, 162, 186)  # #14a2ba
SURFACE = (231, 246, 249)  # #e7f6f9
ACCENT = (239, 230, 47)  # #efe62f
BORDER = (217, 217, 217)  # #d9d9d9
MUTED = (74, 112, 128)  # #4a7080
CARD = (255, 255, 255)

MARK_512_SIZE = 512
MONO_WIDTH = 512
FAVICON_SIZE = 32
APPLE_ICON_SIZE = 180
OG_SIZE = (1200, 630)
OG_MAX_BYTES = 250 * 1024


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--master", default="static/brand/mahasigma-mark-master.png", help="path to the RGBA master PNG")
    parser.add_argument("--out", default="static", help="static output directory (default: static)")
    return parser.parse_args()


def load_trimmed_master(path: Path) -> Image.Image:
    if not path.is_file():
        raise SystemExit(f"Master mark tidak ditemukan: {path}")
    master = Image.open(path).convert("RGBA")
    bbox = master.getchannel("A").getbbox()
    if bbox is None:
        raise SystemExit(f"Master mark tidak punya piksel terlihat: {path}")
    return master.crop(bbox)


def resize_rgba_premultiplied(image: Image.Image, size: tuple[int, int]) -> Image.Image:
    """Resize RGBA in premultiplied space so transparent edges do not darken."""
    if image.size == size:
        return image.copy()
    r, g, b, a = image.split()
    premultiplied = Image.merge(
        "RGBA",
        (ImageChops.multiply(r, a), ImageChops.multiply(g, a), ImageChops.multiply(b, a), a),
    ).resize(size, Image.Resampling.LANCZOS)
    pr, pg, pb, pa = premultiplied.split()
    out = Image.new("RGBA", size, (0, 0, 0, 0))
    src = premultiplied.load()
    dst = out.load()
    for y in range(size[1]):
        for x in range(size[0]):
            rr, gg, bb, aa = src[x, y]
            if aa == 0:
                dst[x, y] = (0, 0, 0, 0)
            else:
                dst[x, y] = (min(255, (rr * 255) // aa), min(255, (gg * 255) // aa), min(255, (bb * 255) // aa), aa)
    return out


def fit_inside(mark: Image.Image, box: tuple[int, int]) -> Image.Image:
    """Scale a trimmed mark to fit a box while preserving its aspect ratio."""
    scale = min(box[0] / mark.width, box[1] / mark.height)
    size = (max(1, round(mark.width * scale)), max(1, round(mark.height * scale)))
    return resize_rgba_premultiplied(mark, size)


def contain_square(mark: Image.Image, side: int) -> Image.Image:
    fitted = fit_inside(mark, (side, side))
    canvas = Image.new("RGBA", (side, side), (0, 0, 0, 0))
    offset = ((side - fitted.width) // 2, (side - fitted.height) // 2)
    canvas.alpha_composite(fitted, offset)
    return canvas


def make_mono(alpha: Image.Image, color: tuple[int, int, int]) -> Image.Image:
    solid = Image.new("RGBA", alpha.size, (*color, 255))
    solid.putalpha(alpha)
    return solid


def make_full_color_icon(mark: Image.Image, side: int, padding_ratio: float = 0.06) -> Image.Image:
    """Favicon full-color: mark asli di-contain di kanvas transparan tanpa distorsi."""
    pad = round(side * padding_ratio)
    fitted = fit_inside(mark, (side - pad * 2, side - pad * 2))
    canvas = Image.new("RGBA", (side, side), (0, 0, 0, 0))
    offset = ((side - fitted.width) // 2, (side - fitted.height) // 2)
    canvas.alpha_composite(fitted, offset)
    return canvas


def make_apple_icon(mark: Image.Image, side: int) -> Image.Image:
    """Apple touch icon opaque: latar surface #e7f6f9 dengan mark full-color di tengah."""
    canvas = Image.new("RGB", (side, side), SURFACE)
    inner = round(side * 0.68)
    fitted = fit_inside(mark, (inner, inner))
    offset = ((side - fitted.width) // 2, (side - fitted.height) // 2)
    canvas.paste(fitted, offset, fitted.getchannel("A"))
    return canvas


def font(size: int) -> ImageFont.FreeTypeFont:
    # Pillow ships Aileron as its scalable default font: deterministic, no extra file.
    return ImageFont.load_default(size=size)


def make_og_image(mark: Image.Image) -> Image.Image:
    ss = 2
    w, h = OG_SIZE[0] * ss, OG_SIZE[1] * ss
    canvas = Image.new("RGB", (w, h), SURFACE)
    draw = ImageDraw.Draw(canvas)

    def s(value: float) -> int:
        return round(value * ss)

    # White card on the tinted surface.
    draw.rounded_rectangle((s(48), s(48), s(1152), s(582)), radius=s(36), fill=CARD, outline=BORDER, width=s(2))

    # Accent bar + eyebrow.
    draw.rounded_rectangle((s(104), s(112), s(176), s(118)), radius=s(3), fill=ACCENT)
    eyebrow_font = font(s(20))
    draw.text((s(190), s(100)), "PLATFORM BELAJAR & TRYOUT SNBT-UTBK", font=eyebrow_font, fill=MUTED)

    # Wordmark as plain text (monogram is not a lockup).
    title_font = font(s(94))
    draw.text((s(100), s(158)), "Mahasigma", font=title_font, fill=PRIMARY, stroke_width=s(2), stroke_fill=PRIMARY)

    tagline_font = font(s(36))
    draw.text((s(104), s(300)), "Belajar terarah, tumbuh berdampak.", font=tagline_font, fill=PRIMARY, stroke_width=s(1), stroke_fill=PRIMARY)

    body_font = font(s(26))
    draw.text((s(104), s(370)), "Latihan soal SNBT-UTBK, materi belajar,", font=body_font, fill=MUTED)
    draw.text((s(104), s(408)), "dan informasi kampus dalam satu ruang belajar.", font=body_font, fill=MUTED)

    draw.text((s(104), s(500)), "mahasigma.cloud", font=font(s(24)), fill=PRIMARY, stroke_width=s(1), stroke_fill=PRIMARY)

    # Full-color mark on the light side of the card. Never flattened without alpha.
    mark_big = fit_inside(mark, (s(360), s(320)))
    mx = s(700) + (s(380) - mark_big.width) // 2
    my = s(60) + (s(510) - mark_big.height) // 2
    canvas.paste(mark_big, (mx, my), mark_big.getchannel("A"))

    return canvas.resize(OG_SIZE, Image.Resampling.LANCZOS)


def save_png(image: Image.Image, path: Path, *, optimize: bool = True) -> int:
    path.parent.mkdir(parents=True, exist_ok=True)
    image.save(path, format="PNG", optimize=optimize)
    return path.stat().st_size


def main() -> None:
    args = parse_args()
    master_path = Path(args.master)
    out = Path(args.out)

    trimmed = load_trimmed_master(master_path)
    alpha = trimmed.getchannel("A")

    results: list[tuple[Path, str, int]] = []

    # 512 full-color, contained in a square canvas without stretching the mark.
    mark_512 = contain_square(trimmed, MARK_512_SIZE)
    path = out / "brand" / "mahasigma-mark-512.png"
    results.append((path, f"{mark_512.width}x{mark_512.height} RGBA", save_png(mark_512, path)))

    # Mono variants keep the master alpha and are trimmed tight to the mark bbox.
    mono_size = (MONO_WIDTH, round(MONO_WIDTH * trimmed.height / trimmed.width))
    mono_alpha = alpha.resize(mono_size, Image.Resampling.LANCZOS)
    for name, color in (("mono-light", SURFACE), ("mono-dark", PRIMARY)):
        image = make_mono(mono_alpha, color)
        path = out / "brand" / f"mahasigma-mark-{name}.png"
        results.append((path, f"{image.width}x{image.height} RGBA", save_png(image, path)))

    # Favicon PNG + SVG wrapper carrying the same PNG as a data URI (both full-color).
    icon = make_full_color_icon(trimmed, FAVICON_SIZE)
    icon_path = out / "icon-32x32.png"
    results.append((icon_path, f"{icon.width}x{icon.height} RGBA full-color (transparan)", save_png(icon, icon_path)))

    buffer = io.BytesIO()
    icon.save(buffer, format="PNG", optimize=True)
    encoded = base64.b64encode(buffer.getvalue()).decode("ascii")
    svg_path = out / "favicon.svg"
    svg_path.parent.mkdir(parents=True, exist_ok=True)
    svg_path.write_text(
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32" width="32" height="32">\n'
        f'  <image width="32" height="32" href="data:image/png;base64,{encoded}"/>\n'
        "</svg>\n",
        encoding="utf-8",
    )
    results.append((svg_path, "32x32 SVG (data URI PNG full-color)", svg_path.stat().st_size))

    # Apple touch icon: opaque surface background, full-color mark, RGB without alpha.
    apple = make_apple_icon(trimmed, APPLE_ICON_SIZE)
    apple_path = out / "apple-icon.png"
    results.append((apple_path, f"{apple.width}x{apple.height} RGB full-color (latar solid #e7f6f9)", save_png(apple, apple_path)))

    # Open Graph image: 1200x630, must stay <= 250 KB.
    og = make_og_image(trimmed)
    og_path = out / "images" / "og-image.png"
    og_size = save_png(og, og_path)
    results.append((og_path, f"{og.width}x{og.height} RGB", og_size))
    if og_size > OG_MAX_BYTES:
        raise SystemExit(f"og-image.png terlalu besar: {og_size} bytes (maks {OG_MAX_BYTES})")

    print(f"Master: {master_path} ({trimmed.width}x{trimmed.height} setelah trim alpha)")
    for path, description, size in results:
        print(f"  {path.as_posix()} — {description} — {size:,} bytes")


if __name__ == "__main__":
    main()
