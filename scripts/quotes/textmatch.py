"""Find a phrase inside diacritized Arabic text and return the exact original span."""
import re

DIACRITICS = re.compile(r"[ؐ-ًؚ-ٰٟۖ-ۭـ‏‎]")
ALEF = str.maketrans({"أ": "ا", "إ": "ا", "آ": "ا", "ٱ": "ا", "ى": "ي", "ة": "ه", "ؤ": "و", "ئ": "ي"})


def _norm_char(c: str) -> str:
    if DIACRITICS.match(c):
        return ""
    return c.translate(ALEF)


def normalize(s: str) -> str:
    out = "".join(_norm_char(c) for c in s)
    out = re.sub(r"[^ء-ي ]", " ", out)
    return re.sub(r"\s+", " ", out).strip()


def _indexed(s: str):
    """Normalized string plus, for each of its chars, the index in s."""
    chars, idx = [], []
    for i, c in enumerate(s):
        n = _norm_char(c)
        if not n:
            continue
        if not re.match(r"[ء-ي]", n):
            n = " "
        if n == " " and (not chars or chars[-1] == " "):
            continue
        chars.append(n)
        idx.append(i)
    return "".join(chars), idx


def extract(text: str, start: str | None, end: str | None) -> str | None:
    """Return text from the phrase `start` through the phrase `end`, keeping original marks."""
    norm, idx = _indexed(text)
    a = 0
    if start:
        a = norm.find(normalize(start))
        if a < 0:
            return None
    b = len(norm)
    if end:
        e = normalize(end)
        p = norm.find(e, a)
        if p < 0:
            return None
        b = p + len(e)
    lo = idx[a]
    hi = idx[b - 1] + 1 if b - 1 < len(idx) else len(text)
    # keep the diacritics that follow the last letter
    while hi < len(text) and DIACRITICS.match(text[hi]):
        hi += 1
    return text[lo:hi].strip()
