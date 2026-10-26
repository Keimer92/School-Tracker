# -*- coding: utf-8 -*-
"""Extract performance indicators from the Mallas Curriculares PDFs into
frontend/src/lib/curriculumData.json.

Usage:
    python scripts/extract_curriculum.py
"""
import json
import os
import re
from pypdf import PdfReader

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
MALLAS = os.path.join(ROOT, "Mallas Curriculares")
OUT = os.path.join(ROOT, "frontend", "src", "lib", "curriculumData.json")

PDFS = [
    ("1st & 2nd.pdf", [1, 2]),
    ("3rd & 4th.pdf", [3, 4]),
    ("5th & 6th.pdf", [5, 6]),
]

ROMAN = {"I": 1, "II": 2, "III": 3, "IV": 4, "V": 5, "VI": 6, "VII": 7, "VIII": 8, "IX": 9}
GRADE_NAMES = {1: "1st Grade", 2: "2nd Grade", 3: "3rd Grade", 4: "4th Grade",
               5: "5th Grade", 6: "6th Grade"}
WORD2NUM = {"FIRST": 1, "SECOND": 2, "THIRD": 3, "FOURTH": 4, "FIFTH": 5, "SIXTH": 6}


def corte_de(unidad):
    if unidad <= 3:
        return 1
    if unidad <= 5:
        return 2
    if unidad <= 7:
        return 3
    return 4


THRESHOLDS = [("g1ind", 70, 225), ("g1content", 225, 360),
              ("g2ind", 360, 465), ("g2content", 465, 760)]


def page_quadrants(page):
    pieces = []

    def visitor(text, cm, tm, font_dict, font_size):
        if text and text.strip():
            pieces.append((tm[4], tm[5], text.strip()))

    page.extract_text(visitor_text=visitor)
    res = {name: [] for name, _, _ in THRESHOLDS}
    for x, y, t in pieces:
        for name, lo, hi in THRESHOLDS:
            if lo <= x < hi:
                res[name].append((x, y, t))
                break

    out = {}
    for name, items in res.items():
        items.sort(key=lambda p: (-round(p[1] / 3.0), p[0]))
        lines = []
        cur = []
        cury = None
        for x, y, t in items:
            if cury is None or abs(y - cury) > 3:
                if cur:
                    cur.sort(key=lambda p: p[0])
                    lines.append(" ".join(p[2] for p in cur))
                cur = [(x, y, t)]
                cury = y
            else:
                cur.append((x, y, t))
        if cur:
            cur.sort(key=lambda p: p[0])
            lines.append(" ".join(p[2] for p in cur))
        out[name] = [ln for ln in lines if ln.strip()]
    return out


def grade_from_lines(lines):
    joined = " ".join(lines)
    m = re.search(r"(FIRST|SECOND|THIRD|FOURTH|FIFTH|SIXTH)\s+GRADE", joined.upper())
    if m:
        return WORD2NUM[m.group(1)]
    return None


def parse_unit_header(lines):
    for line in lines:
        m = re.search(r"UNIT\s*[:\-]?\s*([IVX]+)\s*[-:]?\s*(.*)", line, re.IGNORECASE)
        if m:
            roman = m.group(1).upper()
            if roman in ROMAN:
                name = re.sub(r"\s{2,}", " ", m.group(2).strip(" -:")).strip()
                return ROMAN[roman], name
    return None, None


STOP_MARKERS = ("CONTENT", "VOCABULARY", "GRAMMAR", "SPEAKING", "LISTENING",
                "READING", "WRITING", "SUGGESTED", "EVALUATION")


def extract_indicators(lines):
    indicators = []
    current = None
    in_ind = False
    for line in lines:
        up = line.upper()
        if "PERFORMANCE INDIC" in up:
            in_ind = True
            current = None
            continue
        if "THE STUDENT" in up:
            in_ind = True
            current = None
            continue
        is_stop = False
        stripped = line.strip()
        if stripped.upper() in STOP_MARKERS:
            is_stop = True
        else:
            for mk in STOP_MARKERS:
                if re.match(r"^\d+\.\s*" + mk + r"\b", stripped, re.IGNORECASE):
                    is_stop = True
                    break
            # also bare "Content" anywhere as a standalone word line
            if stripped.upper() == "CONTENT":
                is_stop = True
        if is_stop:
            if in_ind:
                # finalize current before stopping
                if current is not None:
                    desc = " ".join(x.strip() for x in current["buf"] if x.strip())
                    while len(indicators) < current["num"]:
                        indicators.append(None)
                    indicators[current["num"] - 1] = desc
                    current = None
                in_ind = False
            continue
        if not in_ind:
            continue
        m = re.match(r"^(\d+)\.\s+(.+)$", line.strip())
        if m and not re.match(r"^\d+\.\d", line.strip()):
            num = int(m.group(1))
            text = m.group(2).strip()
            if current is not None:
                desc = " ".join(x.strip() for x in current["buf"] if x.strip())
                while len(indicators) < current["num"]:
                    indicators.append(None)
                indicators[current["num"] - 1] = desc
            current = {"num": num, "buf": [text]}
            continue
        if current is not None:
            current["buf"].append(line.strip())
    if current is not None:
        desc = " ".join(x.strip() for x in current["buf"] if x.strip())
        while len(indicators) < current["num"]:
            indicators.append(None)
        indicators[current["num"] - 1] = desc
    # normalize whitespace
    cleaned = []
    for d in indicators:
        if d:
            cleaned.append(re.sub(r"\s+", " ", d).strip())
    indicators = cleaned
    return indicators


def main():
    result = {}
    for pdf_name, grades in PDFS:
        path = os.path.join(MALLAS, pdf_name)
        reader = PdfReader(path)
        pages = reader.pages
        header_indices = []
        for i, p in enumerate(pages):
            q = page_quadrants(p)
            joined = "\n".join(q["g1ind"] + q["g2ind"])
            if "UNIT" in joined.upper() and "PERFORMANCE IND" in joined.upper():
                header_indices.append(i)
        for idx, hi in enumerate(header_indices):
            start = hi
            end = header_indices[idx + 1] if idx + 1 < len(header_indices) else len(pages)
            g1_lines = []
            g2_lines = []
            for j in range(start, end):
                q = page_quadrants(pages[j])
                g1_lines.extend(q["g1ind"])
                g2_lines.extend(q["g2ind"])
            # cut at suggested/evaluation
            def cut(lines):
                out = []
                for ln in lines:
                    if "SUGGESTED" in ln.upper() or "EVALUATION PROCEDURE" in ln.upper():
                        break
                    out.append(ln)
                return out
            g1_lines = cut(g1_lines)
            g2_lines = cut(g2_lines)
            # grade names from first page
            q0 = page_quadrants(pages[hi])
            g1 = grade_from_lines(q0["g1ind"]) or grades[0]
            g2 = grade_from_lines(q0["g2ind"]) or grades[1]
            unit1, name1 = parse_unit_header(q0["g1ind"])
            # The right grade shares the same unit number on a page; its title
            # lives in g2content (not g2ind).
            unit2 = unit1
            # find title line in g2content: first non-grade, non-content line
            name2 = ""
            for ln in q0["g2content"]:
                up = ln.strip().upper()
                if not ln.strip():
                    continue
                if up in ("SECOND GRADE", "SECOND GRADE") or "GRADE" in up:
                    continue
                if up in ("CONTENT",) or up.startswith("CONTENT"):
                    continue
                if re.match(r"^\d", ln.strip()):
                    continue
                name2 = ln.strip()
                break
            inds1 = extract_indicators(g1_lines)
            inds2 = extract_indicators(g2_lines)
            for g, unit, name, inds in ((g1, unit1, name1, inds1), (g2, unit2, name2, inds2)):
                if unit is None:
                    continue
                gname = GRADE_NAMES[g]
                result.setdefault(gname, {})
                result[gname].setdefault(f"Unit {unit}", {
                    "nombre": name,
                    "corte": corte_de(unit),
                    "unidad": unit,
                    "indicadores": [],
                })
                result[gname][f"Unit {unit}"]["indicadores"] = [
                    {"orden": i + 1, "descripcion": d, "instrumento": "escala"} for i, d in enumerate(inds)
                ]
                if name:
                    result[gname][f"Unit {unit}"]["nombre"] = name
    with open(OUT, "w", encoding="utf-8") as f:
        json.dump(result, f, ensure_ascii=False, indent=2)
    print("written", OUT)
    for g in sorted(result):
        print(g, {u: len(result[g][u]["indicadores"]) for u in sorted(result[g], key=lambda x: int(x.split()[1]))})


if __name__ == "__main__":
    main()