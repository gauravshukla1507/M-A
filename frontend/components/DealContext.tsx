"use client";

import { createContext, useContext } from "react";
import type { DealSummary, Finding, Gate, User } from "@/lib/types";

export interface DealCtx {
  id: string;
  summary: DealSummary | null;
  pendingGates: Gate[];
  topFindings: Finding[];
  tick: number;
  refresh: () => void;
  me: User | null;
}

export const DealContext = createContext<DealCtx>({ id: "", summary: null, pendingGates: [], topFindings: [], tick: 0, refresh: () => {}, me: null });
export const useDeal = () => useContext(DealContext);
