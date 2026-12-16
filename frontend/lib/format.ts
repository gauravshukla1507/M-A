import type { Role, Severity } from "./types";

/** Values from the API are USD millions. */
export function money(v: number | undefined | null, digits = 1): string {
  if (v === undefined || v === null || Number.isNaN(v)) return "–";
  const sign = v < 0 ? "−" : "";
  const a = Math.abs(v);
  if (a >= 1) return `${sign}$${a.toFixed(digits)}M`;
  if (a === 0) return "$0";
  return `${sign}$${Math.round(a * 1000)}k`;
}

export const range = (lo: number, hi: number) => (lo === 0 && hi === 0 ? "—" : `${money(lo)}–${money(hi)}`);
export const pct = (v: number, digits = 0) => `${(v * 100).toFixed(digits)}%`;
export const usd = (v: number) => `$${v.toFixed(0)}`;

export function ago(iso?: string): string {
  if (!iso) return "";
  const s = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000);
  if (s < 60) return `${Math.round(s)}s ago`;
  if (s < 3600) return `${Math.round(s / 60)}m ago`;
  if (s < 86400) return `${Math.round(s / 3600)}h ago`;
  return `${Math.round(s / 86400)}d ago`;
}

export function clock(iso?: string): string {
  if (!iso) return "";
  return new Date(iso).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" });
}

export const roleLabel: Record<Role, string> = {
  deal_lead: "Deal Lead",
  diligence_lead: "Diligence Lead",
  domain_reviewer: "Domain Reviewer",
  integration_lead: "Integration Lead",
  executive_approver: "Executive Approver",
  tenant_admin: "Tenant Admin",
};

export const sevOrder: Record<Severity, number> = { critical: 0, high: 1, medium: 2, low: 3 };

export const domainLabel: Record<string, string> = {
  architecture: "Architecture",
  hosting: "Hosting",
  oss: "Open source",
  cyber: "Cyber",
  engineering: "Engineering",
  regulatory: "Regulatory",
  qoe: "Financial (QoE)",
  legal: "Legal",
  tax: "Tax",
  commercial: "Commercial",
  hr: "HR & people",
  esg: "ESG",
  landscape: "Landscape",
};

export const gateKindLabel: Record<string, string> = {
  plan: "Agent plan",
  evidence_requests: "Seller requests",
  finding: "Finding",
  synergy_total: "Synergy total",
  scenario: "Scenario",
  blueprint: "Blueprint",
  ic_memo: "IC memo export",
  budget: "Budget",
  export: "Export release",
  plan_change: "Plan change",
  disposition: "Deal decision",
  synergy_actual: "Finance sign-off",
  day1_go: "Day-1 go/no-go",
};

export const dispositionLabel: Record<string, string> = {
  price: "Price adjustment",
  escrow: "Escrow / holdback",
  warranty: "Warranty or indemnity",
  condition: "Condition precedent",
  covenant: "Pre-closing covenant",
  integration: "Integration action",
  accept: "Accept the risk",
  walk_away: "Walk away",
};

export const stageLabel: Record<string, string> = {
  identified: "Identified",
  validated: "Validated",
  planned: "Planned",
  in_execution: "In execution",
  realized: "Realized",
};
export const stages = ["identified", "validated", "planned", "in_execution", "realized"];

export const kindLabel: Record<string, string> = {
  adviser_report: "Adviser report",
  cim: "CIM",
  architecture: "Architecture doc",
  sbom: "SBOM",
  cloud_inventory: "Cloud inventory",
  repo_metadata: "Repo metadata",
  ci_config: "CI config",
  iac: "Infrastructure as code",
  contract: "Contract",
  qa: "Seller Q&A",
  cmdb: "CMDB export",
  policy: "Policy",
  scan: "Scan output",
  document: "Document",
  public_signals: "Outside-in signals",
};
