import type { Metadata } from "next";
import "@fontsource-variable/hanken-grotesk";
import "@fontsource/newsreader/400.css";
import "@fontsource/newsreader/500.css";
import "./globals.css";
import { Shell } from "@/components/Shell";

export const metadata: Metadata = {
  title: "Accreta — Agentic M&A Intelligence",
  description: "From thesis to realized value: evidence-backed technology diligence, synergy and integration planning.",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body>
        <Shell>{children}</Shell>
      </body>
    </html>
  );
}
