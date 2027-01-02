"""Makes the faces the Android app is drawn in: FluidUI's own, with the letters
of Persian, and of Arabic, put in, which they have not. What a face lacks is
looked for among the system's fonts, but Wails cannot read those on Android
(wailsapp/wails#6896).

What is put in is Vazirmatn's for the text, and Vazir Code's, whose letters are
all as wide, for logs and the terminal. Every letter and sign that FluidUI's
faces have stays theirs.

    fonts.py <directory to write to>
"""

import hashlib
import io
import sys
import urllib.request
import zipfile
from pathlib import Path

from fontTools import subset
from fontTools.designspaceLib import AxisDescriptor, DesignSpaceDocument, SourceDescriptor
from fontTools.merge import Merger
from fontTools.merge.options import Options
from fontTools.ttLib import TTFont
from fontTools.ttLib.scaleUpem import scale_upem
from fontTools.varLib import build, instancer

WAILS = "https://raw.githubusercontent.com/wailsapp/wails/v3.2.0/v3/internal/fluidui/assets/"
RELEASES = "https://github.com/rastikerdar/"

# Where each face is from, and its SHA-256.
INTER = (WAILS + "Inter.ttf", "29160a80ff49ddcab2c97711247e08b1fab27a484a329ce8b813d820dc559031")
MONO = (WAILS + "IoskeleyMonoTerm-Regular.ttf", "0a347609c8f3a356233371396b474c5b5a82967330ec0672243f04a3277c3e7f")
MONO_BOLD = (WAILS + "IoskeleyMonoTerm-SemiBold.ttf", "760e90023f962f4b652671c4d4b93d56840caa88e656a816213d393f29ec5c10")
VAZIRMATN = (RELEASES + "vazirmatn/releases/download/v33.003/vazirmatn-v33.003.zip", "0a9afd41967e6f57096a56a181a23f81a2b999b62f1f2a4e4b26736580854fdb")
VAZIR_CODE = (RELEASES + "vazir-code-font/releases/download/v1.1.2/vazir-code-font-v1.1.2.zip", "5c10819faef1d281db03703a82d498815b3d73b83badfa3100f9bbcd893b071e")

# The blocks of Unicode Persian and Arabic are written with, and the signs
# that join letters or keep them apart.
ARABIC = [
    *range(0x0600, 0x0700), *range(0x0750, 0x0780), *range(0x08A0, 0x0900),
    *range(0x200C, 0x2010), *range(0xFB50, 0xFE00), *range(0xFE70, 0xFEFF),
]

# What shapes the letters: the forms they join in, and where marks go.
SHAPING = ["ccmp", "locl", "isol", "init", "medi", "fina", "rlig", "liga", "calt", "kern", "mark", "mkmk"]

WEIGHTS = (100, 400, 900)
SIZES = (14, 32)


def fetch(source):
    address, expected = source
    with urllib.request.urlopen(address) as answer:
        content = answer.read()

    found = hashlib.sha256(content).hexdigest()
    if found != expected:
        raise SystemExit(f"{address} is not what it was: its SHA-256 is {found}")

    return content


def unpacked(source, name):
    with zipfile.ZipFile(io.BytesIO(fetch(source))) as archive:
        return archive.read(name)


def opened(content):
    return TTFont(io.BytesIO(content))


def copied(font):
    buffer = io.BytesIO()
    font.save(buffer)

    return opened(buffer.getvalue())


def arabic(font, lacking):
    """font with nothing but the letters of Arabic that lacking has not."""
    options = subset.Options(layout_scripts=["arab"], layout_features=SHAPING, glyph_names=True, notdef_outline=True, hinting=False)
    options.drop_tables += ["MATH", "FFTM"]

    subsetter = subset.Subsetter(options)
    subsetter.populate(unicodes=set(ARABIC) - set(lacking.getBestCmap()))
    subsetter.subset(font)

    return font


def merged(base, letters):
    """base with letters' glyphs, and its own measures and name."""
    for font in (base, letters):
        for table in ("DSIG", "STAT", "meta"):
            if table in font:
                del font[table]

    files = []
    for font in (base, letters):
        file = io.BytesIO()
        font.save(file)
        file.seek(0)
        files.append(file)

    font = Merger(Options(drop_tables=["DSIG", "STAT", "meta"])).merge(files)
    for table, fields in {
        "hhea": ("ascent", "descent", "lineGap"),
        "OS/2": ("sTypoAscender", "sTypoDescender", "sTypoLineGap", "usWinAscent", "usWinDescent", "sxHeight", "sCapHeight", "fsSelection", "usWeightClass", "panose"),
        "post": ("underlinePosition", "underlineThickness", "isFixedPitch"),
    }.items():
        for field in fields:
            if hasattr(base[table], field):
                setattr(font[table], field, getattr(base[table], field))

    return font


def named(font, name, notice):
    """font called name: what was changed is not to be taken for what it was."""
    style = font["name"].getDebugName(2) or "Regular"
    font["name"].names = []
    for number, text in {0: notice, 1: name, 2: style, 3: name + " " + style, 4: name + " " + style, 5: "Version 1.0", 6: name.replace(" ", "") + "-" + style.replace(" ", ""),
                         13: "This Font Software is licensed under the SIL Open Font License, Version 1.1.", 14: "https://openfontlicense.org"}.items():
        font["name"].setName(text, number, 3, 1, 0x409)

    font["head"].created = font["head"].modified = 0
    font.recalcTimestamp = False

    return font


def text_face():
    """Inter, whose weight and size vary, with Vazirmatn's letters, whose
    weight does."""
    inter, vazirmatn = opened(fetch(INTER)), opened(unpacked(VAZIRMATN, "fonts/variable/Vazirmatn[wght].ttf"))
    notice = inter["name"].getDebugName(0) + ". " + vazirmatn["name"].getDebugName(0)
    letters = arabic(vazirmatn, inter)

    space = DesignSpaceDocument()
    for axis in inter["fvar"].axes:
        described = AxisDescriptor(tag=axis.axisTag, name=axis.axisTag, minimum=axis.minValue, default=axis.defaultValue, maximum=axis.maxValue)
        space.addAxis(described)

    for size in SIZES:
        for weight in WEIGHTS:
            drawn = merged(
                instancer.instantiateVariableFont(copied(inter), {"wght": weight, "opsz": size}),
                instancer.instantiateVariableFont(copied(letters), {"wght": weight}),
            )
            space.addSource(SourceDescriptor(font=drawn, location={"wght": weight, "opsz": size}, name=f"{weight}-{size}"))

    font, _, _ = build(space)
    font["avar"] = inter["avar"]

    return named(font, "Tarhche Text", notice)


def mono_face(source, letters):
    """A monospace face with Vazir Code's letters, as wide as its own."""
    mono = opened(fetch(source))
    notice = mono["name"].getDebugName(0) + " " + letters["name"].getDebugName(0).replace("\n", ". ")

    added = arabic(copied(letters), mono)
    scale_upem(added, mono["head"].unitsPerEm)

    width = mono["hmtx"]["a"][0]
    for glyph, (advance, bearing) in added["hmtx"].metrics.items():
        if advance > 0:
            added["hmtx"][glyph] = (width, bearing)

    return named(merged(mono, added), "Tarhche Mono", notice)


def main(into):
    code = opened(unpacked(VAZIR_CODE, "Vazir-Code-Hack.ttf"))
    for name, font in {
        "text.ttf": text_face(),
        "mono.ttf": mono_face(MONO, code),
        "mono-bold.ttf": mono_face(MONO_BOLD, code),
    }.items():
        font.save(Path(into, name))


main(*sys.argv[1:])
