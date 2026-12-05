"""Build internal/quote/quotes.json from spec.py, pulling Quran and hadith text from the source data."""
import json
import os
import re
import sys

from spec import HADITH, NARRATED, QURAN, SAYINGS, THEMES, WISDOM
from textmatch import extract, normalize

DL = os.environ.get("QUOTES_DATA", os.path.join(os.path.dirname(__file__), ".data"))
BOOK_AR = {
    "bukhari": "البخاري", "muslim": "مسلم", "tirmidhi": "الترمذي",
    "abudawud": "أبو داود", "ibnmajah": "ابن ماجه", "nasai": "النسائي",
}
GRADE_AR = {"sahih": "صحيح", "hasan": "حسن", "hasan sahih": "حسن صحيح", "hasan isnaad": "حسن"}

errors = []
# A few hadiths describe the Prophet ﷺ instead of quoting him; the subject is added here.
PREFIX = {("abudawud", 1319): "كان النبي ﷺ "}

quran = {(v["chapter"], v["verse"]): v["text"] for v in json.load(open(f"{DL}/quransimple.json"))["quran"]}
surah_names = {s["id"]: s["name"] for s in json.load(open(f"{DL}/package/dist/quran.json"))}
books = {b: {h["hadithnumber"]: h for h in json.load(open(f"{DL}/ara-{b}.json"))["hadiths"]} for b in BOOK_AR}

items = []


def add(kind, text, source, theme):
    items.append({"id": len(items) + 1, "type": kind, "text": text, "source": source,
                  "theme": theme, "theme_ar": THEMES[theme]})


seen = set()
for surah, a, b, start, end, theme in QURAN:
    key = (surah, a, b, start, end)
    if key in seen:
        errors.append(f"duplicate quran {key}")
        continue
    seen.add(key)
    parts = []
    for n in range(a, b + 1):
        t = quran[(surah, n)]
        if n == 1 and surah != 1:
            words = t.split(" ")
            if normalize(" ".join(words[:4])) == "بسم الله الرحمن الرحيم":
                t = " ".join(words[4:])
        t = t.replace("۞", "").strip()
        s = start if n == a else None
        e = end if n == b else None
        got = extract(t, s, e) if (s or e) else t
        if got is None:
            errors.append(f"quran {surah}:{n} phrase not found: {s!r} / {e!r}")
            break
        parts.append(got)
    else:
        ref = f"{a}" if a == b else f"{a}-{b}"
        add("ayah", "﴿" + " ۝ ".join(parts) + "﴾", f"سورة {surah_names[surah]}: {ref}", theme)


def hadith_number(h):
    return str(h["arabicnumber"]).split(".")[0]


def grade(book, h):
    if book in ("bukhari", "muslim"):
        return "صحيح"
    gs = [g["grade"].strip().lower() for g in h.get("grades", [])]
    if not gs:
        return None
    return GRADE_AR.get(gs[0], gs[0])


LETTER = "[\u0621-\u064A]"


def clean(t):
    t = re.sub(r"[\u200f\u200e\"()]", "", t)
    # Old print spelling used in the hadith editions -> modern spelling.
    # "لاَ", "إِلاَّ", "عَمَلاً": the marks sit after the alef; move them before it.
    t = re.sub(f"({LETTER})ا([\u064B\u064E\u0651]+)",
               lambda m: m[1] + "".join(sorted(m[2], key=lambda c: c != "\u0651")) + "ا", t)
    # "شَىْءٍ", "عَلَىَّ", "حَىُّ": a dotless ya carrying sukun or shadda is a real ya.
    t = re.sub("ى(?=[\u064B-\u0650]*[\u0651\u0652])", "ي", t)
    # The editions mark pauses with a lone "." inside the text.
    t = re.sub(r"\s*\.\s+(?=\S)", " ", t)
    t = re.sub(r"\s+", " ", t).strip()
    t = re.sub(r"\s+([،,.])", r"\1", t)
    return t.rstrip(" .،,")


for book, num, start, end, kind, theme in HADITH:
    h = books[book][num]
    if isinstance(start, list):
        segs = [extract(h["text"], s, e) for s, e in start]
        got = None if None in segs else end.join(clean(x) for x in segs)
    else:
        got = extract(h["text"], start, end)
    if got is None:
        errors.append(f"hadith {book} {num} phrase not found: {start!r} / {end!r}")
        continue
    g = grade(book, h)
    if g not in ("صحيح", "حسن", "حسن صحيح"):
        errors.append(f"hadith {book} {num} grade not accepted: {g}")
        continue
    src = f"رواه {BOOK_AR[book]} ({hadith_number(h)})"
    if book not in ("bukhari", "muslim"):
        src += f"، {g}"
    src = {"qudsi": "حديث قدسي، ", "nuzul": "حديث النزول، ", "dhunnun": "دعوة ذي النون، ", "sayyid": "سيد الاستغفار، "}.get(kind, "") + src
    add("hadith", PREFIX.get((book, num), "") + clean(got), src, theme)

for book, num, start, end, who, theme in NARRATED:
    got = extract(books[book][num]["text"], start, end)
    if got is None:
        errors.append(f"narrated {book} {num} phrase not found")
        continue
    add("saying", clean(got), who, theme)

for text, who, theme in SAYINGS:
    add("poetry" if "..." in text else "saying", text, who, theme)

for text, who, theme in WISDOM:
    if "..." in text:
        kind = "poetry"
    elif who == "دعاء":
        kind = "dua"
    elif who in ("حكمة",) or who.startswith("مثل"):
        kind = "wisdom"
    else:
        kind = "saying"
    add(kind, text, who, theme)

# A macOS banner shows about two lines; longer text is cut off.
MAX_VISIBLE = 95
for it in items:
    visible = re.sub(r"[\u0610-\u061A\u064B-\u065F\u0670\u06D6-\u06ED]", "", it["text"])
    if len(visible) > MAX_VISIBLE:
        errors.append(f"too long for a notification ({len(visible)}): #{it['id']} {it['source']}")

texts = {}
for it in items:
    k = normalize(it["text"])
    if k in texts:
        errors.append(f"duplicate text: #{texts[k]} and #{it['id']}")
    texts[k] = it["id"]

if errors:
    print("\n".join(errors))
    sys.exit(1)

out = {
    "version": 2,
    "attribution": {
        "quran": "Tanzil Quran Text (Simple), Copyright (C) Tanzil Project, CC BY 3.0, https://tanzil.net — text kept verbatim",
        "hadith": "Arabic hadith text from fawazahmed0/hadith-api (Unlicense), https://github.com/fawazahmed0/hadith-api",
    },
    "themes": THEMES,
    "quotes": items,
}
json.dump(out, open(sys.argv[1], "w"), ensure_ascii=False, indent=2)
from collections import Counter
print(len(items), Counter(i["type"] for i in items))
print(Counter(i["theme"] for i in items))
