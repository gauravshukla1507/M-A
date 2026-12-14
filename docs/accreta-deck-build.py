import sys, copy
from pptx import Presentation
from pptx.util import Inches, Pt, Emu
from pptx.dml.color import RGBColor
from pptx.enum.shapes import MSO_SHAPE
from pptx.enum.text import PP_ALIGN, MSO_ANCHOR
from pptx.chart.data import CategoryChartData
from pptx.enum.chart import XL_CHART_TYPE, XL_LEGEND_POSITION, XL_LABEL_POSITION

SRC, OUT = sys.argv[1], sys.argv[2]

# Palette taken from the reference deck
NAVY = RGBColor(0x10, 0x00, 0x5D)
BLUE = RGBColor(0x39, 0x56, 0xA5)
TEAL = RGBColor(0x15, 0x60, 0x82)
LAV = RGBColor(0xDA, 0xDB, 0xF1)
LAV2 = RGBColor(0xC0, 0xC1, 0xD7)
PERI = RGBColor(0xB4, 0xC6, 0xE7)
RED = RGBColor(0xB4, 0x1E, 0x26)
BLACK = RGBColor(0, 0, 0)
GREY = RGBColor(0x55, 0x55, 0x55)
WHITE = RGBColor(0xFF, 0xFF, 0xFF)
SOFT = RGBColor(0xF3, 0xF4, 0xFA)
FONT = "Arial"

prs = Presentation(SRC)
sldIdLst = prs.slides._sldIdLst
ids = list(sldIdLst)
keep_title, keep_thanks = ids[0], ids[13]
for sid in ids:
    if sid is keep_title or sid is keep_thanks:
        continue
    prs.part.drop_rel(sid.rId)
    sldIdLst.remove(sid)

body_layout = next(l for l in prs.slide_masters[0].slide_layouts if l.name == "1_Body variation 1")


def set_runs(tf, paras):
    """Replace text of existing paragraphs, keeping first-run formatting."""
    ps = tf.paragraphs
    for i, text in enumerate(paras):
        p = ps[i]
        runs = p.runs
        runs[0].text = text
        for r in runs[1:]:
            r._r.getparent().remove(r._r)
    for p in ps[len(paras):]:
        p._p.getparent().remove(p._p)


def tb(slide, x, y, w, h, paras, size=14, color=BLACK, bold=False, align=PP_ALIGN.LEFT,
       anchor=MSO_ANCHOR.TOP, italic=False, margin=0, bullet=False, space=4, name=None):
    s = slide.shapes.add_textbox(Inches(x), Inches(y), Inches(w), Inches(h))
    if name:
        s.name = name
    tf = s.text_frame
    tf.word_wrap = True
    tf.margin_left = tf.margin_right = Inches(margin)
    tf.margin_top = tf.margin_bottom = Inches(0.02)
    tf.vertical_anchor = anchor
    if isinstance(paras, str):
        paras = [paras]
    for i, para in enumerate(paras):
        p = tf.paragraphs[0] if i == 0 else tf.add_paragraph()
        p.alignment = align
        p.space_after = Pt(space)
        runs = para if isinstance(para, list) else [(para, {})]
        for text, o in runs:
            r = p.add_run()
            r.text = text
            f = r.font
            f.name = FONT
            f.size = Pt(o.get("size", size))
            f.bold = o.get("bold", bold)
            f.italic = o.get("italic", italic)
            f.color.rgb = o.get("color", color)
        if bullet:
            _bullet(p)
    return s


def _bullet(p):
    from pptx.oxml.ns import qn
    pPr = p._p.get_or_add_pPr()
    pPr.set("marL", str(Inches(0.22)))
    pPr.set("indent", str(-Inches(0.22)))
    for tag in ("a:buFont", "a:buChar", "a:buNone"):
        for e in pPr.findall(qn(tag)):
            pPr.remove(e)
    bf = pPr.makeelement(qn("a:buFont"), {"typeface": "Arial"})
    bc = pPr.makeelement(qn("a:buChar"), {"char": "•"})
    pPr.append(bf)
    pPr.append(bc)


def shape(slide, kind, x, y, w, h, fill, text=None, size=14, color=WHITE, bold=False,
          line=None, align=PP_ALIGN.CENTER, anchor=MSO_ANCHOR.MIDDLE, margin=0.08, name=None, adj=None):
    s = slide.shapes.add_shape(kind, Inches(x), Inches(y), Inches(w), Inches(h))
    if name:
        s.name = name
    if adj:
        for i, v in enumerate(adj):
            s.adjustments[i] = v
    if fill is None:
        s.fill.background()
    else:
        s.fill.solid()
        s.fill.fore_color.rgb = fill
    if line is None:
        s.line.fill.background()
    else:
        s.line.color.rgb = line
        s.line.width = Pt(1)
    s.shadow.inherit = False
    if text is not None:
        tf = s.text_frame
        tf.word_wrap = True
        tf.margin_left = tf.margin_right = Inches(margin)
        tf.margin_top = tf.margin_bottom = Inches(0.03)
        tf.vertical_anchor = anchor
        paras = text if isinstance(text, list) else [text]
        for i, para in enumerate(paras):
            p = tf.paragraphs[0] if i == 0 else tf.add_paragraph()
            p.alignment = align
            runs = para if isinstance(para, list) else [(para, {})]
            for t, o in runs:
                r = p.add_run()
                r.text = t
                f = r.font
                f.name = FONT
                f.size = Pt(o.get("size", size))
                f.bold = o.get("bold", bold)
                f.italic = o.get("italic", False)
                f.color.rgb = o.get("color", color)
    return s


def new_slide(title, notes, sub=None):
    s = prs.slides.add_slide(body_layout)
    ph = s.placeholders[14]
    ph.left, ph.top, ph.width, ph.height = Emu(102017), Emu(235826), Emu(10240588), Emu(560000)
    tf = ph.text_frame
    r = tf.paragraphs[0].add_run()
    r.text = title
    r.font.size = Pt(32)
    r.font.bold = True
    r.font.name = FONT
    r.font.color.rgb = BLACK
    if sub:
        tb(s, 0.5, 0.92, 11.0, 0.4, sub, size=16, color=GREY)
    s.notes_slide.notes_text_frame.text = notes
    return s


def number_badge(slide, x, y, n, fill=TEAL, d=0.5):
    shape(slide, MSO_SHAPE.OVAL, x, y, d, d, fill, str(n), size=16, bold=True, margin=0)


# ---------------------------------------------------------------- 1 Title
title = prs.slides[0]
for sh in title.placeholders:
    idx = sh.placeholder_format.idx
    if idx == 10:
        ps = sh.text_frame.paragraphs
        rs = ps[0].runs
        rs[0].text = "Accreta: Agentic M&A Intelligence"
        rs[1].text = "From Technology Diligence to Realized Value"
        for extra in ps[1:]:
            extra._p.getparent().remove(extra._p)
    elif idx == 11:
        set_runs(sh.text_frame, ["Evidence-linked findings, human-gated decisions and auditable synergy capture on one platform"])
title.notes_slide.notes_text_frame.text = (
    "Good [morning/afternoon], everyone. Today we will walk through Accreta, our agentic platform for M&A technology "
    "diligence and value realization. The core idea is simple: every finding is linked to evidence, every consequential "
    "output is approved by a named person, and the diligence work flows straight into decisions, an integration blueprint "
    "and synergies that are tracked until they are actually realized.")

# ---------------------------------------------------------------- 2 Why
s = new_slide("Why M&A value leaks after the deal is signed",
    "Let's start with why this matters. Most deal value is not lost in the data room, it is lost in the hand-offs. "
    "Over half of acquirers in public deals destroyed shareholder value. Four times in ten, diligence did not give a usable "
    "roadmap to capture synergies. Successful acquirers are more than twice as confident their synergies are real and "
    "auditable, and very few assess talent before signing. PwC calls this the decision gap: choices made late, left open, "
    "or never turned into funded actions with measurable value commitments. That gap is exactly where Accreta sits.",
    sub="The problem is not a lack of diligence. It is the gap between findings and funded decisions.")
stats = [
    ("57.2%", "of acquirers in 3,000+ public deals destroyed shareholder value", "KPMG"),
    ("42%", "of the time, pre-merger diligence gave no adequate roadmap for capturing synergies", "McKinsey"),
    ("27% vs 62%", "of limited-success vs successful acquirers are very confident their synergies are auditable", "PwC"),
    ("16%", "of acquirers assess leadership and talent before signing", "PwC"),
]
cw, gap, x0 = 2.85, 0.3, 0.5
for i, (big, lbl, src) in enumerate(stats):
    x = x0 + i * (cw + gap)
    shape(s, MSO_SHAPE.ROUNDED_RECTANGLE, x, 1.65, cw, 3.1, SOFT, name=f"Stat card {i+1}", adj=[0.06])
    tb(s, x + 0.25, 1.9, cw - 0.5, 1.0, big, size=36 if len(big) < 7 else 30, color=TEAL, bold=True, anchor=MSO_ANCHOR.MIDDLE)
    tb(s, x + 0.25, 2.95, cw - 0.5, 1.3, lbl, size=15, color=BLACK)
    tb(s, x + 0.25, 4.3, cw - 0.5, 0.3, "Source: " + src, size=10, color=GREY, italic=True)
shape(s, MSO_SHAPE.ROUNDED_RECTANGLE, 0.5, 5.15, 12.3, 1.2, NAVY,
      [[("The decision gap: ", {"bold": True, "size": 18}),
        ("critical choices are made too late, left open, or never turned into funded actions with measurable value commitments.", {"size": 16})]],
      align=PP_ALIGN.LEFT, margin=0.35, name="Decision gap callout", adj=[0.12])
tb(s, 0.5, 6.5, 12.3, 0.3, "Sources: KPMG public-deal synergy study; McKinsey, Where mergers go wrong; PwC 2026 M&A Integration Survey (via HLS Forum).",
   size=10, color=GREY)

# ---------------------------------------------------------------- 3 Challenges
s = new_slide("Business challenges in M&A technology diligence",
    "Four challenges come up in every deal we see. First, the decision gap: diligence produces a report, but nothing turns a "
    "finding into a price adjustment, an SPA protection, a condition or an integration action. Second, value leakage: "
    "synergies live in a spreadsheet as targets, never as signed-off actuals. Third, fragmented evidence: data rooms, "
    "repositories, SBOMs and cloud inventories sit in silos, and AI output without citations is not trusted by an "
    "investment committee. Fourth, regulatory exposure: clean teams, insider lists, personal data and the EU AI Act all "
    "apply to the deal room itself. Each of these is a design requirement for Accreta.")
quads = [
    ("The Decision Gap", ["Findings get no price, SPA, CP or integration call",
                          "Critical choices are made late or left open",
                          "Diligence never reaches the bid model"],
     "Financial statements and material contracts drive 38% and 21% of RWI paid losses (Aon)"),
    ("Value Leakage", ["Synergies tracked as targets, not signed-off actuals",
                       "No baseline lock, finance sign-off or cost-to-achieve",
                       "Dis-synergies and retention costs go unrecorded"],
     "Nearly 70% of mergers missed expected revenue synergies (McKinsey)"),
    ("Fragmented Evidence", ["Data room, repos, SBOMs and cloud data in silos",
                             "Manual review of thousands of documents",
                             "AI output without citations is not trusted at IC"],
     "Tech-DD reports rarely connect to the integration work that follows (CAST)"),
    ("Regulatory & Trust Exposure", ["Clean-team and gun-jumping rules on sensitive data",
                                     "EU / UK MAR insider lists and wall-crossing",
                                     "GDPR, DPDP and EU AI Act duties on deal data"],
     "FTC imposed a record $5.6M gun-jumping penalty in January 2025"),
]
qw, qh = 6.0, 2.65
for i, (hd, bl, proof) in enumerate(quads):
    x = 0.5 + (i % 2) * (qw + 0.3)
    y = 1.05 + (i // 2) * (qh + 0.3)
    shape(s, MSO_SHAPE.ROUNDED_RECTANGLE, x, y, qw, qh, SOFT, name=f"Challenge card {i+1}", adj=[0.05])
    number_badge(s, x + 0.25, y + 0.2, i + 1)
    tb(s, x + 0.9, y + 0.22, qw - 1.1, 0.45, hd, size=20, bold=True, anchor=MSO_ANCHOR.MIDDLE)
    tb(s, x + 0.9, y + 0.75, qw - 1.15, 1.3, bl, size=14, bullet=True, space=3)
    tb(s, x + 0.9, y + 2.02, qw - 1.15, 0.5, proof, size=12, color=TEAL, italic=True)

# ---------------------------------------------------------------- 4 Lifecycle
s = new_slide("One connected lifecycle, diligence to value",
    "Here is the lifecycle Accreta covers. It starts with a mandate that becomes an agent plan, which a deal lead approves "
    "before anything runs. Agents then work through the evidence, a verifier challenges every finding, and a human approves it. "
    "Approved findings become deal decisions and re-size the value case. That flows into the integration blueprint, the "
    "100-day plan and closing items, and finally into value realization where synergies are tracked to signed-off actuals. "
    "The red markers show where a named human must approve before work moves on.",
    sub="Six stages, each closed by a role-checked human gate before work moves on.")
stages = [
    ("Mandate|& Plan", ["Mandate parsed and versioned", "Agent task plan (DAG)", "Budget & runtime caps"]),
    ("Agentic|Diligence", ["Landscape, architecture", "OSS, cyber, engineering", "Hosting & regulatory"]),
    ("Verify &|Approve", ["Verifier challenges claims", "Evidence-gated approval", "Restricted labels kept"]),
    ("Decide &|Value", ["Price, escrow, warranty, CP", "Synergy re-sizing & NPV", "CFO scenario choice"]),
    ("Blueprint|& Close", ["Workstreams, 100-day plan", "Consent & closing checklist", "Jira / MS Project export"]),
    ("Integrate|& Realize", ["RAID, Day-1, TSA register", "Baseline lock & actuals", "Four-eyes sign-off"]),
]
fills = [NAVY, NAVY, BLUE, BLUE, TEAL, TEAL]
sw, sg = 2.05, 0.0
for i, (hd, items) in enumerate(stages):
    x = 0.5 + i * 2.05
    kind = MSO_SHAPE.PENTAGON if i == 0 else MSO_SHAPE.CHEVRON
    st = shape(s, kind, x, 1.6, 2.15, 0.95, fills[i], hd.split("|"), size=13, bold=True, margin=0.1,
          name=f"Stage {i+1}", adj=[0.25])
    st.text_frame.margin_left = Inches(0.32 if i else 0.1)
    st.text_frame.margin_right = Inches(0.22)
    if i < 5:
        shape(s, MSO_SHAPE.DIAMOND, x + 1.9, 2.67, 0.3, 0.3, RED, name=f"Human gate {i+1}")
    shape(s, MSO_SHAPE.ROUNDED_RECTANGLE, x + 0.08, 3.1, 1.9, 2.1, SOFT, name=f"Stage {i+1} detail", adj=[0.06])
    tb(s, x + 0.2, 3.23, 1.7, 1.9, items, size=12, space=8)
shape(s, MSO_SHAPE.DIAMOND, 0.55, 5.5, 0.3, 0.3, RED, name="Legend gate")
tb(s, 1.0, 5.45, 11.5, 0.4, "Human gate: a named person with the right role approves; exports and memo release need a second person (four-eyes)",
   size=14, anchor=MSO_ANCHOR.MIDDLE)
shape(s, MSO_SHAPE.ROUNDED_RECTANGLE, 0.5, 6.05, 12.3, 0.75, LAV,
      [[("Learning loop: ", {"bold": True, "color": BLACK}),
        ("realized results 12 to 24 months after baseline lock calibrate the value model for the next deal", {"color": BLACK})]],
      size=14, align=PP_ALIGN.LEFT, margin=0.3, name="Learning loop", adj=[0.2])

# ---------------------------------------------------------------- 5 Architecture
s = new_slide("Accreta Architecture",
    "Like any platform we build, Accreta is organised in four layers. The data and trust platform at the bottom pulls in the "
    "data room, repositories, SBOMs and cloud inventories into an isolated, encrypted workspace per deal. The intelligence "
    "layer runs the agents: a conductor that plans, specialist diligence analysers, a verifier, model extraction and the value "
    "models. The process layer turns that into governed work: approval gates, deal decisions, the 100-day plan, RAID and TSAs, "
    "pushed into Jira or ServiceNow. And the experience layer is what the deal team and the investment committee actually see.",
    sub="AI-infused 4-tier platform: per-deal data foundation through to decision-ready outputs.")
tiers = [
    ("Experience", "Decision-ready outputs", ["Command Center", "IC memo & Board brief", "CFO brief", "Deal Q&A (cites or abstains)", "KPI dashboard"]),
    ("Process", "Gated, four-eyes workflows", ["Approval gates", "Deal decisions", "100-day plan", "RAID, Day-1 & TSA", "Jira / ServiceNow push"]),
    ("Intelligence", "Agents & value models", ["Conductor planner", "Diligence analysers", "Verifier", "Model extraction", "Synergy NPV"]),
    ("Data & Trust", "Encrypted per-deal workspace", ["VDR folder sync", "GitHub, SBOM & scans", "Cloud inventory & CMDB", "Per-deal AES-256 keys", "Hash-chained audit"]),
]
shape(s, MSO_SHAPE.UP_ARROW, 0.5, 1.45, 0.45, 5.3, PERI, name="Layer arrow", adj=[0.5, 0.35])
for i, (nm, desc, hexes) in enumerate(tiers):
    y = 1.5 + i * 1.33
    shape(s, MSO_SHAPE.PENTAGON, 1.1, y, 3.0, 1.1, LAV,
          [[(nm, {"bold": True, "size": 20, "color": BLACK})], [(desc, {"size": 13, "color": BLACK})]],
          align=PP_ALIGN.LEFT, margin=0.2, name=f"Layer {nm}", adj=[0.25])
    for j, h in enumerate(hexes):
        shape(s, MSO_SHAPE.HEXAGON, 4.35 + j * 1.7, y, 1.6, 1.1, TEAL, h, size=12, margin=0.12,
              name=f"{nm} capability {j+1}", adj=[0.22, 1.1547])

# ---------------------------------------------------------------- 6 Agentic engine
s = new_slide("Agentic engine with evidence-first guardrails",
    "Now let's look inside the intelligence layer. The conductor turns the mandate into a plan of around twenty tasks, which a "
    "deal lead approves. Specialist agents run the analysis, and a verifier then challenges each finding against the evidence; "
    "in our demo, it catches a hosting claim in the CIM that contradicts the architecture documents and verifies it in a second round. "
    "Only then does a human approve. On the right are the guardrails that make this usable at an investment committee: "
    "no finding without a citation, no model quote that is not word for word, metered spend with a hard gate, and screening "
    "for injected content and personal data before anything reaches a model.",
    sub="Agents do the reading; people make the calls. Nothing reaches a memo without evidence and approval.")
flow = [
    ("Conductor", "Turns the mandate into a ~20-task plan the Deal Lead approves", NAVY),
    ("Specialist agents", "Landscape, architecture, OSS, cyber, engineering, hosting, regulatory", BLUE),
    ("Verifier", "Challenges each finding against the evidence; contradictions re-run", TEAL),
    ("Human approval", "Named approver with the right role; evidence required", RED),
]
for i, (hd, d, col) in enumerate(flow):
    y = 1.55 + i * 1.3
    shape(s, MSO_SHAPE.ROUNDED_RECTANGLE, 0.5, y, 2.2, 0.95, col, hd, size=15, bold=True, name=f"Flow {hd}", adj=[0.15])
    tb(s, 2.9, y, 3.0, 0.95, d, size=13, anchor=MSO_ANCHOR.MIDDLE)
    if i < 3:
        shape(s, MSO_SHAPE.DOWN_ARROW, 1.45, y + 0.98, 0.3, 0.3, LAV2, name=f"Flow arrow {i+1}")
guards = [
    ("Evidence-gated findings", "At least one supporting citation and a verified or overridden verifier state before approval"),
    ("Word-for-word quotes", "Model-proposed findings survive only if the quote appears exactly in the cited chunk"),
    ("Metered spend", "Every model call priced from token counts; budget pauses at 80% for approval"),
    ("Input screening", "Injected documents quarantined; personal data redacted on ingest"),
    ("Inherited restrictions", "Findings inherit HR-sensitive or clean-team labels from their evidence"),
]
gx, gw = 6.35, 6.45
for i, (hd, d) in enumerate(guards):
    y = 1.55 + i * 1.03
    shape(s, MSO_SHAPE.ROUNDED_RECTANGLE, gx, y, gw, 0.9, SOFT, name=f"Guard {i+1}", adj=[0.12])
    shape(s, MSO_SHAPE.HEXAGON, gx + 0.18, y + 0.17, 0.62, 0.56, TEAL, str(i + 1), size=14, bold=True, margin=0, adj=[0.25, 1.1547])
    tb(s, gx + 1.0, y + 0.06, gw - 1.15, 0.8,
       [[(hd, {"bold": True, "size": 14})], [(d, {"size": 12})]], anchor=MSO_ANCHOR.MIDDLE, space=1)

# ---------------------------------------------------------------- 7 Roles
s = new_slide("Role-checked gates: who decides what",
    "Gates only accept the roles that own them, and anything that leaves the tenant needs a second person. In the demo, Priya "
    "as Deal Lead approves the plan and findings and requests exports; Elena as CFO chooses the value scenario, releases exports "
    "and signs off actuals; Daniel as Integration Lead runs execution and reports actuals, which he cannot sign off himself. "
    "A team member without HR clearance sees the key-person finding as restricted, and the tenant administrator owns barriers, "
    "keys, legal hold and deletion certificates.",
    sub="Gates accept only the roles that own them. Anything leaving the tenant needs a second person.")
roles = [
    ("Deal Lead", ["Approves the agent plan", "Approves findings", "Proposes deal decisions", "Requests exports & memo release"], NAVY),
    ("CFO", ["Chooses value scenario", "Confirms deal decisions", "Releases exports (four-eyes)", "Locks baseline, signs off actuals"], BLUE),
    ("Integration Lead", ["Sets workstream status", "Runs Day-1, RAID & TSAs", "Reports actuals with evidence", "Pushes work to Jira / ServiceNow"], TEAL),
    ("Team member", ["Works the findings", "Sees restricted items redacted", "Must acknowledge insider duties", "Deal Q&A within clearance"], BLUE),
    ("Tenant admin", ["Information barriers", "HR & clean-team clearances", "Keys, backups, legal hold", "Deletion certificates"], NAVY),
]
rw = 2.3
for i, (nm, acts, col) in enumerate(roles):
    x = 0.5 + i * (rw + 0.2)
    ini = {"Deal Lead": "DL", "CFO": "CFO", "Integration Lead": "IL", "Team member": "TM", "Tenant admin": "TA"}[nm]
    shape(s, MSO_SHAPE.OVAL, x + rw / 2 - 0.45, 1.5, 0.9, 0.9, col, ini, size=20, bold=True, margin=0, name=f"Role icon {nm}")
    tb(s, x, 2.5, rw, 0.45, nm, size=18, bold=True, align=PP_ALIGN.CENTER)
    shape(s, MSO_SHAPE.ROUNDED_RECTANGLE, x, 3.05, rw, 2.55, SOFT, name=f"Role card {nm}", adj=[0.06])
    tb(s, x + 0.15, 3.2, rw - 0.3, 2.3, acts, size=13, bullet=True, space=6)
shape(s, MSO_SHAPE.ROUNDED_RECTANGLE, 0.5, 5.95, 12.3, 0.8, LAV,
      [[("Four-eyes rule: ", {"bold": True, "color": BLACK}),
        ("the person who requests an export, memo release or actual cannot also release or sign it off", {"color": BLACK})]],
      size=15, align=PP_ALIGN.LEFT, margin=0.3, name="Four-eyes callout", adj=[0.2])

# ---------------------------------------------------------------- 8 Value realization
s = new_slide("Value realization: from target to signed-off actual",
    "This is where Accreta goes beyond a diligence tool. Every synergy line moves through stage gates, from identified to "
    "realized. At close, finance locks the baseline. From then on, the integration lead reports monthly actuals with evidence, "
    "and a different person in finance signs them off; only signed-off actuals count as realized value. Revenue synergies "
    "count at contribution margin, dis-synergies reduce the net, and the NPV ramps each line from its start month. The bid "
    "model exports to Excel with live formulas. Twelve to twenty-four months later, results pool across deals to calibrate "
    "the next value case.",
    sub="Synergies move through stage-gates; only actuals signed off by finance count as realized value.")
gates = ["Identified", "Validated", "Planned", "In execution", "Realized"]
for i, g in enumerate(gates):
    x = 0.5 + i * 2.5
    kind = MSO_SHAPE.PENTAGON if i == 0 else MSO_SHAPE.CHEVRON
    col = [LAV2, PERI, BLUE, TEAL, NAVY][i]
    tc = BLACK if i < 2 else WHITE
    shape(s, kind, x, 1.55, 2.6, 0.8, col, g, size=16, bold=True, color=tc, margin=0.3 if i else 0.15, name=f"Gate {g}", adj=[0.3])
cols = [
    ("Lock & track", ["Baseline locked by finance at close", "Monthly actuals with evidence", "Cost-to-achieve against budget", "Tracking survives model reruns"]),
    ("Net & value", ["Revenue synergies at contribution margin", "Dis-synergy lines reduce net value", "Synergy NPV ramps from start month", "Bid-model Excel with live formulas"]),
    ("Learn & calibrate", ["Results 12 to 24 months after lock", "Pooled across deals by category", "Calibration = median realized ÷ target", "Bounded 0.3 to 1.5; needs 3 lines"]),
]
for i, (hd, items) in enumerate(cols):
    x = 0.5 + i * 4.2
    shape(s, MSO_SHAPE.ROUNDED_RECTANGLE, x, 2.75, 3.9, 3.0, SOFT, name=f"Value column {i+1}", adj=[0.05])
    number_badge(s, x + 0.25, 2.95, i + 1, fill=[BLUE, TEAL, NAVY][i])
    tb(s, x + 0.9, 2.97, 2.8, 0.45, hd, size=18, bold=True, anchor=MSO_ANCHOR.MIDDLE)
    tb(s, x + 0.3, 3.6, 3.4, 2.0, items, size=14, bullet=True, space=6)
tb(s, 0.5, 6.05, 12.3, 0.7,
   [[("Why it matters: ", {"bold": True}),
     ("frequent acquirers that track synergies systematically meet or exceed targets 75% of the time (Bain 2026), and early TSA exit adds about 5 to 7% in business value capture (PwC).", {})]],
   size=14, color=BLACK)

# ---------------------------------------------------------------- 9 Governance
s = new_slide("Governance and trust, built in from day one",
    "Governance is Accreta's strongest asset, and it is built in rather than bolted on. Identity comes from the client's SSO "
    "with step-up MFA for approvals. Every deal has its own encryption key, which rotates on a schedule and can be "
    "crypto-shredded with a deletion certificate. The audit log is hash-chained. For deal-room regulation we keep insider lists "
    "in EU MAR order, clean-team tiers and information barriers. Personal data is redacted on ingest and deals can be pinned "
    "to a region. And in production, no deal data reaches a model until the provider's no-training and zero-retention terms are recorded.",
    sub="Controls a regulated deal team and its vendor-risk function will ask for.")
tiles = [
    ("Identity & access", "OIDC SSO with PKCE, step-up MFA for approvals, SCIM provisioning, no default identity"),
    ("Per-deal encryption", "AES-256-GCM key per deal, scheduled rotation, crypto-shred with deletion certificate"),
    ("Audit trail", "Hash-chained audit log with input and output hashes; gated audit export"),
    ("Deal-room compliance", "Insider list with EU MAR export, wall-crossing, clean-team tier, information barriers"),
    ("Privacy & residency", "Personal data redacted on ingest; deals pinned to a region for storage and model use"),
    ("AI assurance", "Provider no-training and zero-retention terms required; AI notice on every memo; no employee ranking"),
]
tw, th = 3.9, 2.25
for i, (hd, d) in enumerate(tiles):
    x = 0.5 + (i % 3) * (tw + 0.3)
    y = 1.5 + (i // 3) * (th + 0.3)
    shape(s, MSO_SHAPE.ROUNDED_RECTANGLE, x, y, tw, th, SOFT, name=f"Trust tile {i+1}", adj=[0.06])
    shape(s, MSO_SHAPE.HEXAGON, x + 0.25, y + 0.25, 0.7, 0.6, [NAVY, BLUE, TEAL][i % 3], str(i + 1), size=16, bold=True, margin=0, adj=[0.25, 1.1547])
    tb(s, x + 1.15, y + 0.25, tw - 1.35, 0.6, hd, size=18, bold=True, anchor=MSO_ANCHOR.MIDDLE)
    tb(s, x + 0.25, y + 1.0, tw - 0.5, 1.15, d, size=14)

# ---------------------------------------------------------------- 10 Business value
s = new_slide("Business value for deal teams",
    "Bringing it together: agentic diligence, human gates and a complete evidence trail. What that gives a deal team is "
    "four things. Findings an investment committee can trust, because every one traces to its source and approver. Diligence "
    "that turns into priced decisions rather than a report on a shelf. Synergies tracked to signed-off actuals, net of "
    "dis-synergies and cost-to-achieve. And a governed deal room that stands up to antitrust, market-abuse and privacy scrutiny. "
    "The mandate is to close the decision gap.")
tb(s, 0.5, 2.0, 4.5, 3.2,
   ["Agentic Diligence", "+", "Human Gates", "+", "Evidence Trail"],
   size=26, bold=True, align=PP_ALIGN.CENTER, anchor=MSO_ANCHOR.MIDDLE, space=6)
shape(s, MSO_SHAPE.RIGHT_ARROW, 5.25, 3.1, 1.3, 1.0, LAV2, name="Value arrow")
outs = [
    "Findings the IC can trust: each traced to its source document and named approver",
    "Diligence becomes priced decisions: price, escrow, warranty, condition or integration action",
    "Synergies tracked to signed-off actuals, net of dis-synergies and cost-to-achieve",
    "A governed deal room ready for antitrust, MAR and privacy scrutiny",
]
for i, o in enumerate(outs):
    shape(s, MSO_SHAPE.ROUNDED_RECTANGLE, 6.9, 1.2 + i * 1.3, 5.9, 1.0, PERI, o, size=15, color=BLACK,
          align=PP_ALIGN.LEFT, margin=0.25, name=f"Outcome {i+1}", adj=[0.15])
tb(s, 0.5, 6.35, 12.3, 0.45, "Mandate: Close the decision gap between diligence and realized value",
   size=18, bold=True, align=PP_ALIGN.CENTER)

# ---------------------------------------------------------------- 11 Delivery status
s = new_slide("MVP delivery status against the PRD",
    "Where are we today? Of the thirty-four functional requirements in the MVP PRD, twenty-five are fully built and nine are "
    "built with a stated limitation, for example the data-room connector works through export-folder sync until we have a "
    "partner agreement for a native API, and there is no OCR for scanned documents yet. On top of the PRD we closed the main "
    "gaps from our own analysis: the finding-to-decision loop, value realization, integration execution, deal-room "
    "compliance and the learning loop. The backend has a full test suite including a Gate 2 evaluation harness.",
    sub="34 functional requirements from the Accreta MVP PRD (Zensar, Nov 2026).")
cd = CategoryChartData()
cd.categories = ["Built", "Built with stated limitation"]
cd.add_series("Requirements", (25, 9))
gf = s.shapes.add_chart(XL_CHART_TYPE.DOUGHNUT, Inches(0.5), Inches(1.5), Inches(4.6), Inches(4.6), cd)
gf.name = "PRD status chart"
ch = gf.chart
ch.has_legend = True
ch.legend.position = XL_LEGEND_POSITION.BOTTOM
ch.legend.include_in_layout = False
ch.legend.font.size = Pt(12)
ch.legend.font.name = FONT
plot = ch.plots[0]
plot.vary_by_categories = True
from pptx.oxml.ns import qn as _qn
_hs = plot._element.find(_qn("c:holeSize"))
if _hs is not None: _hs.set("val", "62")
plot.has_data_labels = True
dl = plot.data_labels
dl.font.size = Pt(16)
dl.font.bold = True
dl.font.name = FONT
dl.font.color.rgb = WHITE
dl.show_value = True
for idx, col in enumerate([TEAL, BLUE]):
    pt = plot.series[0].points[idx]
    pt.format.fill.solid()
    pt.format.fill.fore_color.rgb = col
tb(s, 1.85, 3.15, 1.9, 0.7, [[("25 / 34", {"bold": True, "size": 22})], [("fully built", {"size": 12, "color": GREY})]],
   align=PP_ALIGN.CENTER, anchor=MSO_ANCHOR.MIDDLE, space=0)
tb(s, 5.6, 1.5, 7.2, 0.4, "Added beyond the PRD", size=20, bold=True)
added = [
    ("Finding → decision loop", "Approved findings become price, escrow, warranty, CP or integration decisions, confirmed by a second person"),
    ("Value realization", "Baseline lock, stage-gates, monthly actuals with evidence, finance sign-off, dis-synergies"),
    ("Integration execution", "Workstream status, RAID, IT Day-1 checklist, TSA register, dependencies"),
    ("Deal-room compliance", "Insider list, clean team, PII redaction, region pinning, adviser findings"),
    ("Production platform", "PostgreSQL persistence, separate key store, S3 backups, key rotation, Gate 2 eval harness"),
]
for i, (hd, d) in enumerate(added):
    y = 2.05 + i * 0.92
    shape(s, MSO_SHAPE.OVAL, 5.6, y + 0.12, 0.3, 0.3, TEAL, name=f"Added marker {i+1}")
    tb(s, 6.1, y, 6.7, 0.85, [[(hd, {"bold": True, "size": 14})], [(d, {"size": 12})]], space=1)
tb(s, 0.5, 6.45, 12.3, 0.35,
   "Limitations include: VDR via export-folder sync (no native API yet), no OCR for scanned PDFs, effort-model ranges are placeholders until calibrated on delivery actuals.",
   size=11, color=GREY, italic=True)

# ---------------------------------------------------------------- 12 Roadmap
s = new_slide("What comes next: decisions and partners needed",
    "The remaining items are not just code; each needs a decision or a partner. Partner integrations: native APIs for "
    "Datasite and Intralinks, SharePoint, CMDB imports and licensed company-data feeds. Platform hardening: OCR, a vector "
    "index and knowledge graph, a customer key vault or HSM, and multi-instance deployment. And proof: SOC 2 and ISO "
    "certifications, measured extraction accuracy on real, labelled data rooms, and calibrating the effort model on real deals. "
    "Our ask today is to pick a pilot deal and agree which of these to prioritise.",
    sub="The remaining scope needs a decision or a partner, not just more code.")
road = [
    ("Partner integrations", NAVY, ["Native Datasite / Intralinks APIs", "SharePoint via Microsoft Graph", "ServiceNow CMDB / LeanIX import", "Licensed company-data & security-ratings feeds"]),
    ("Platform hardening", BLUE, ["OCR for scanned documents", "Vector index & typed knowledge graph", "Customer key vault / HSM", "Multi-instance deployment, model failover"]),
    ("Assurance & proof", TEAL, ["SOC 2 Type II, ISO 27001 / 42001", "Measured extraction accuracy on labelled data rooms", "Effort model calibrated on real deals", "Teams approval add-in"]),
]
for i, (hd, col, items) in enumerate(road):
    x = 0.5 + i * 4.2
    shape(s, MSO_SHAPE.ROUNDED_RECTANGLE, x, 1.5, 3.9, 0.75, col, hd, size=18, bold=True, name=f"Roadmap {hd}", adj=[0.15])
    shape(s, MSO_SHAPE.ROUNDED_RECTANGLE, x, 2.4, 3.9, 2.75, SOFT, name=f"Roadmap {hd} detail", adj=[0.05])
    tb(s, x + 0.25, 2.55, 3.4, 2.5, items, size=14, bullet=True, space=8)
shape(s, MSO_SHAPE.ROUNDED_RECTANGLE, 0.5, 5.45, 12.3, 1.3, NAVY,
      [[("Next steps", {"bold": True, "size": 18})],
       [("1. Select a pilot deal and data room     2. Prioritise partner integrations     3. Start the SOC 2 readiness period", {"size": 15})]],
      align=PP_ALIGN.LEFT, margin=0.35, name="Next steps", adj=[0.12])

# ---------------------------------------------------------------- order: thank-you last
sldIdLst.remove(keep_thanks)
sldIdLst.append(keep_thanks)
thanks = prs.slides[len(prs.slides) - 1]
thanks.notes_slide.notes_text_frame.text = "Thank you. Happy to take questions, or walk through the live demo."

prs.core_properties.title = "Accreta: Agentic M&A Intelligence & Value Realization"
prs.save(OUT)
print("saved", OUT, len(prs.slides), "slides")
