"""Generate a hand-drawn style lifecycle flow for Accreta as SVG-in-HTML."""
import math, random, html, sys

random.seed(7)
W, H = 2600, 1880
FONT = "'Noteworthy','Chalkboard SE','Bradley Hand','Comic Sans MS',cursive"
INK = "#1d2a3a"

def jit(v, a=2.2):
    return v + random.uniform(-a, a)

def rough_line(x1, y1, x2, y2, a=2.0, segs=None):
    n = segs or max(2, int(math.hypot(x2 - x1, y2 - y1) / 60))
    pts = [(x1 + (x2 - x1) * i / n, y1 + (y2 - y1) * i / n) for i in range(n + 1)]
    pts = [(jit(x, a), jit(y, a)) if 0 < i < n else (jit(x, 1), jit(y, 1)) for i, (x, y) in enumerate(pts)]
    d = f"M{pts[0][0]:.1f},{pts[0][1]:.1f}"
    for i in range(1, len(pts)):
        px, py = pts[i - 1]; x, y = pts[i]
        d += f" Q{(px + x) / 2 + random.uniform(-a, a):.1f},{(py + y) / 2 + random.uniform(-a, a):.1f} {x:.1f},{y:.1f}"
    return d

def rough_rect(x, y, w, h, stroke=INK, fill="none", sw=2.4, passes=2):
    out = []
    if fill != "none":
        out.append(f'<path d="M{jit(x,3)},{jit(y,3)} L{jit(x+w,3)},{jit(y,3)} L{jit(x+w,3)},{jit(y+h,3)} L{jit(x,3)},{jit(y+h,3)} Z" fill="{fill}" stroke="none"/>')
    for p in range(passes):
        o = 3 if p else 0
        d = " ".join([rough_line(x - o, y + o * .3, x + w + o, y - o * .2),
                      rough_line(x + w + o * .2, y - o, x + w - o * .3, y + h + o),
                      rough_line(x + w + o, y + h - o * .3, x - o, y + h + o * .2),
                      rough_line(x - o * .2, y + h + o, x + o * .3, y - o)])
        out.append(f'<path d="{d}" fill="none" stroke="{stroke}" stroke-width="{sw if p == 0 else sw * .55}" stroke-linecap="round" opacity="{1 if p == 0 else .55}"/>')
    return "\n".join(out)

def hatch(x, y, w, h, color, gap=14):
    """Light diagonal pencil hatching for a highlighted area."""
    out = []
    for i in range(-int(h), int(w), gap):
        x1, y1 = x + i, y + h
        x2, y2 = x + i + h, y
        # clip to the box
        if x1 < x: y1 -= (x - x1); x1 = x
        if x2 > x + w: y2 += (x2 - (x + w)); x2 = x + w
        if x2 <= x1: continue
        out.append(f'<path d="{rough_line(x1, y1, x2, y2, 1.2, 2)}" stroke="{color}" stroke-width="1.3" opacity=".35" fill="none"/>')
    return "\n".join(out)

def text(x, y, s, size=22, color=INK, weight="normal", anchor="start", rot=None):
    r = f' transform="rotate({rot} {x} {y})"' if rot is not None else f' transform="rotate({random.uniform(-.6,.6):.2f} {x} {y})"'
    return f'<text x="{x}" y="{y}" font-family="{FONT}" font-size="{size}" fill="{color}" font-weight="{weight}" text-anchor="{anchor}"{r}>{html.escape(s)}</text>'

def arrow(x1, y1, x2, y2, color=INK, bend=0, sw=2.6, dash=None):
    mx, my = (x1 + x2) / 2, (y1 + y2) / 2
    nx, ny = -(y2 - y1), (x2 - x1)
    L = math.hypot(nx, ny) or 1
    cx, cy = mx + nx / L * bend + random.uniform(-4, 4), my + ny / L * bend + random.uniform(-4, 4)
    d = f"M{jit(x1,1)},{jit(y1,1)} Q{cx:.1f},{cy:.1f} {x2:.1f},{y2:.1f}"
    ang = math.atan2(y2 - cy, x2 - cx)
    hl = 18
    a1 = (x2 - hl * math.cos(ang - .45), y2 - hl * math.sin(ang - .45))
    a2 = (x2 - hl * math.cos(ang + .45), y2 - hl * math.sin(ang + .45))
    da = f' stroke-dasharray="{dash}"' if dash else ""
    return (f'<path d="{d}" fill="none" stroke="{color}" stroke-width="{sw}" stroke-linecap="round"{da}/>'
            f'<path d="M{a1[0]:.1f},{a1[1]:.1f} L{x2:.1f},{y2:.1f} L{a2[0]:.1f},{a2[1]:.1f}" fill="none" stroke="{color}" stroke-width="{sw}" stroke-linecap="round" stroke-linejoin="round"/>')

def gate(x, y, label, color="#c0392b"):
    """Hand-drawn octagon 'stop' badge = human approval gate."""
    r = 24
    pts = [(x + r * math.cos(math.pi / 8 + i * math.pi / 4) + random.uniform(-1.5, 1.5), y + r * math.sin(math.pi / 8 + i * math.pi / 4) + random.uniform(-1.5, 1.5)) for i in range(8)]
    d = "M" + " L".join(f"{a:.1f},{b:.1f}" for a, b in pts) + " Z"
    return (f'<path d="{d}" fill="#fde2df" stroke="{color}" stroke-width="2.4"/>'
            + text(x, y + 6, "✋", 18, color, anchor="middle", rot=0)
            + text(x + 32, y + 7, label, 17, color, "bold"))

def star(x, y, s="NEW"):
    return (f'<path d="{rough_line(x-34, y-14, x+34, y-14, 1)} {rough_line(x+34,y-14,x+34,y+12,1)} {rough_line(x+34,y+12,x-34,y+12,1)} {rough_line(x-34,y+12,x-34,y-14,1)}" fill="#fff3b0" stroke="#b7791f" stroke-width="2"/>'
            + text(x, y + 6, s, 16, "#8a5a00", "bold", "middle", rot=-4))

PERSONA = {  # name, colour
    "Priya": ("Priya · Deal Lead", "#2b6cb0"),
    "Marcus": ("Marcus · Diligence Lead", "#2f855a"),
    "Aisha": ("Aisha · Reviewer", "#6b46c1"),
    "Daniel": ("Daniel · Integration Lead", "#c05621"),
    "Elena": ("Elena · CFO / Exec", "#b83280"),
    "Sam": ("Sam · Tenant Admin", "#4a5568"),
    "Agents": ("AI agents", "#0e7c86"),
}

def chip(x, y, who):
    label, c = PERSONA[who]
    w = int(8.4 * len(label)) + 24
    return (f'<path d="{rough_line(x, y, x + w, y, 1)} {rough_line(x + w, y, x + w, y + 28, 1)} {rough_line(x + w, y + 28, x, y + 28, 1)} {rough_line(x, y + 28, x, y, 1)}" fill="{c}22" stroke="{c}" stroke-width="1.8"/>'
            + text(x + 11, y + 20, label, 16, c, "bold")), w

BW, BH = 440, 330
GAPX = 62
X0 = 70
ROWS = [250, 790, 1330]

steps = [
    # row 1  (left → right)
    dict(n=1, t="Open a deal workspace", who=["Priya"], b=["Codename, target, EV range, thesis", "Members only — others get 404", "Own encryption key per deal", "Info barrier for same-target deals"]),
    dict(n=2, t="Capture the mandate", who=["Priya", "Agents"], b=["Thesis → objectives, value levers,", "  deal-breakers, priority questions", "Assumed synergy, approved regions", "Every edit versioned"]),
    dict(n=3, t="Plan the agents' work", who=["Agents", "Priya"], b=["Conductor drafts a ~20-task plan", "  (task graph + est. cost)", "Edit / remove tasks", "Budget & runtime cap set"], gate="Plan approval"),
    dict(n=4, t="Bring in the evidence", who=["Marcus"], b=["VDR folder sync · uploads · GitHub", "SBOM, scans, cloud inventory, CMDB", "Prompt-injection screen → quarantine", "Classify, chunk, hash, dedupe"]),
    dict(n=5, t="Agents investigate", who=["Agents"], b=["Landscape · Code & Architecture", "OSS & Cyber · Regulatory/data flows", "Outside-in profile · interview guide", "Live activity stream (hashed I/O)"]),
    # row 2  (right → left)
    dict(n=6, t="Verifier challenges findings", who=["Agents"], b=["Every claim → evidence chain", "Contradictions vs seller docs (CIM)", "Missing proof → seller question", "Confidence scored, ranges in $"], gate="Send seller requests"),
    dict(n=7, t="Humans review findings", who=["Aisha", "Marcus"], b=["Approve / edit / reject / override", "No evidence = cannot approve", "HR-sensitive findings redacted", "Deal Q&A cites or abstains"], gate="Finding approval"),
    dict(n=8, t="Decide what each finding does", who=["Priya", "Elena"], new=True, b=["Price cut · escrow · warranty", "Condition precedent · integration · accept", "Proposer ≠ confirmer (four-eyes)", "→ closing list, RAID log, consents"], gate="Confirm decision"),
    dict(n=9, t="Size the value", who=["Agents", "Elena"], b=["Overlap: target ↔ acquirer systems", "Synergy lines + one-off cost P10–P90", "Scenarios: absorb / coexist / ...", "CFO chooses the scenario"], gate="Synergy total + scenario"),
    dict(n=10, t="Draft the Integration Blueprint", who=["Agents", "Daniel"], b=["Workstreams traced to findings", "100-day plan (editable)", "Synergy register — owner required", "Jira CSV · Excel · MS Project XML"], gate="Baseline blueprint"),
    # row 3  (left → right)
    dict(n=11, t="Report to the IC & board", who=["Priya", "Elena"], b=["IC memo · board brief · CFO brief", "Built only from approved content", "Footnoted · AI notice · illustrative ranges", "Word / HTML / Markdown"], gate="Release export (4-eyes)"),
    dict(n=12, t="Sign & close", who=["Priya", "Marcus"], new=True, b=["Signing & closing checklist", "  (price, SPA protection, CPs)", "Change-of-control consents", "  scanned from contracts → tracked"]),
    dict(n=13, t="Day 1 & integration", who=["Daniel"], new=True, b=["Workstream status (+ reason if at risk)", "IT Day-1 readiness checklist", "RAID log (risks, issues, deps)", "TSAs: owner, $/month, exit date"]),
    dict(n=14, t="Realize the value", who=["Daniel", "Elena"], new=True, b=["Lock baseline → stage-gates", "Monthly actuals + evidence", "Finance signs off (not the reporter)", "Dis-synergies cut net value"], gate="Finance sign-off"),
    dict(n=15, t="Close the deal workspace", who=["Sam"], b=["Close / abandon → legal hold?", "Retention job or manual delete", "Crypto-shred the deal key", "Deletion certificate issued"]),
]

PAPER = "#fbf8f0"
svg = [f'<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{H}" viewBox="0 0 {W} {H}">',
       f'<rect width="{W}" height="{H}" fill="{PAPER}"/>']
# faint notebook rules
for yy in range(60, H, 38):
    svg.append(f'<line x1="0" y1="{yy}" x2="{W}" y2="{yy}" stroke="#d8e4f0" stroke-width="1"/>')
svg.append(f'<line x1="42" y1="0" x2="42" y2="{H}" stroke="#f0b8b8" stroke-width="1.5"/>')

# title
svg.append(text(X0, 82, "Accreta — the whole deal lifecycle, end to end", 50, INK, "bold", rot=-.8))
svg.append(f'<path d="{rough_line(X0, 100, X0 + 1060, 96, 2.5)}" stroke="#e53e3e" stroke-width="3.5" fill="none"/>')
svg.append(text(X0, 142, "Agents draft  →  people approve at every ✋ gate  →  everything leaves an audit trail", 25, "#4a5568"))

# phase bands
bands = [(ROWS[0], "DILIGENCE", "#3182ce"), (ROWS[1], "DECIDE & VALUE", "#805ad5"), (ROWS[2], "CLOSE, INTEGRATE, REALIZE", "#dd6b20")]
for k, (y, lbl, c) in enumerate(bands):
    svg.append(text(X0 - 6 + (BW / 2 + 40 if k == 2 else 0), y - 26, lbl, 22, c, "bold", rot=0))

pos = {}
for i, s in enumerate(steps):
    row, col = divmod(i, 5)
    if row == 1:
        col = 4 - col
    x = X0 + col * (BW + GAPX)
    y = ROWS[row]
    pos[s["n"]] = (x, y)
    fill = "#fff6cf" if s.get("new") else "#fffdf7"
    svg.append(rough_rect(x, y, BW, BH, INK, fill, 2.6))
    # number circle
    cx, cy = x + 30, y + 34
    svg.append(f'<ellipse cx="{jit(cx,1)}" cy="{jit(cy,1)}" rx="22" ry="20" fill="{INK}" transform="rotate(-8 {cx} {cy})"/>')
    svg.append(text(cx, cy + 8, str(s["n"]), 22, "#fff", "bold", "middle", rot=0))
    svg.append(text(x + 62, y + 42, s["t"], 27, INK, "bold"))
    if s.get("new"):
        svg.append(star(x + BW - 44, y - 6))
    cx = x + 18
    for who in s["who"]:
        g, w = chip(cx, y + 62, who)
        svg.append(g)
        cx += w + 10
    for j, b in enumerate(s["b"]):
        bullet = "•" if not b.startswith("  ") else " "
        svg.append(text(x + 22, y + 130 + j * 36, f"{bullet} {b.strip()}" if bullet == "•" else f"   {b.strip()}", 20.5, "#2d3748"))
    if s.get("gate"):
        svg.append(gate(x + 40, y + BH - 26, s["gate"]))

# arrows along the snake
for n in range(1, 15):
    (x1, y1), (x2, y2) = pos[n], pos[n + 1]
    if y1 == y2:
        if x2 > x1:
            svg.append(arrow(x1 + BW + 6, y1 + BH / 2, x2 - 8, y2 + BH / 2, bend=-14))
        else:
            svg.append(arrow(x1 - 6, y1 + BH / 2, x2 + BW + 8, y2 + BH / 2, bend=14))
    else:
        # drop to next row
        svg.append(arrow(x1 + BW / 2, y1 + BH + 8, x2 + BW / 2, y2 - 46, bend=-40 if x1 > W / 2 else 40, sw=3))

# feedback loops (dashed)
x6, y6 = pos[6]; x4, y4 = pos[4]
svg.append(arrow(x6 + BW - 60, y6 - 8, x4 + BW - 110, y4 + BH + 10, "#718096", bend=-30, sw=2, dash="9 7"))
svg.append(text(x4 + 40, y4 + BH + 80, "seller answers & new evidence", 18, "#718096", rot=-2))
svg.append(text(x4 + 40, y4 + BH + 104, "→ re-plan (>10% cost = gate)", 18, "#718096", rot=-2))
x8, y8 = pos[8]; x13, y13 = pos[13]
svg.append(arrow(x8 + BW - 70, y8 + BH + 8, x13 + BW - 70, y13 - 12, "#b7791f", bend=-18, sw=2, dash="9 7"))
svg.append(text(x8 + BW - 60, y8 + BH + 70, "'integration action'", 18, "#8a5a00", rot=-2))
svg.append(text(x8 + BW - 60, y8 + BH + 94, "  → RAID log", 18, "#8a5a00", rot=-2))
x9, y9 = pos[9]; x14, y14 = pos[14]
svg.append(arrow(x9 + BW / 2 + 60, y9 + BH + 8, x14 + 120, y14 - 12, "#b7791f", bend=-70, sw=2, dash="9 7"))
svg.append(text(x9 + 40, y9 + BH + 60, "approved synergy lines", 18, "#8a5a00", rot=-2))
svg.append(text(x9 + 40, y9 + BH + 84, "become tracked targets", 18, "#8a5a00", rot=-2))

# always-on strip at bottom
by = ROWS[2] + BH + 52
svg.append(rough_rect(X0, by, W - 2 * X0, 120, "#4a5568", "#eef2f7", 2))
svg.append(text(X0 + 20, by + 38, "ALWAYS ON, AT EVERY STEP", 22, "#4a5568", "bold", rot=0))
always = ["🔗 Hash-chained audit log", "🔔 Notifications · SLA reminders · Teams/Slack", "🔐 SSO (OIDC) · SCIM · step-up MFA", "📊 KPIs: cycle time, intervention rate, cost", "🧪 Gate-2 eval harness", "🚫 Hard limits: no bids, no signing, no ranking people"]
for k, a in enumerate(always):
    col, r = divmod(k, 2)
    svg.append(text(X0 + 20 + col * 820, by + 72 + r * 32, a, 20, "#2d3748"))

# legend top right
lx, ly = W - 760, 40
svg.append(rough_rect(lx, ly, 690, 150, "#4a5568", "#ffffff", 1.8))
svg.append(gate(lx + 40, ly + 40, "= human approval gate (agents never self-approve)"))
svg.append(star(lx + 50, ly + 90))
svg.append(text(lx + 100, ly + 96, "= added from the gap analysis", 19, "#8a5a00"))
svg.append(f'<path d="{rough_line(lx + 22, ly + 128, lx + 86, ly + 128, 1)}" stroke="#718096" stroke-width="2" stroke-dasharray="9 7" fill="none"/>')
svg.append(text(lx + 100, ly + 134, "= feedback loop / hand-off", 19, "#718096"))

svg.append("</svg>")
out = sys.argv[1]
open(out, "w").write(f'<!doctype html><html><head><meta charset="utf-8"><style>html,body{{margin:0;background:{PAPER}}}</style></head><body>{"".join(svg)}</body></html>')
print("wrote", out)
