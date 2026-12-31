import "@fontsource/inter/400.css";
import "@fontsource/inter/500.css";
import "@fontsource/inter/600.css";
import "@fontsource/instrument-serif/400-italic.css";
import type { Metadata } from "next";
import "./globals.css";
import "./typography.css";
import { Providers, Header, Footer } from "@/components/shell";
export const metadata: Metadata = {
  title: "Kataret — The future is a market.",
  applicationName: "Kataret",
  description:
    "Kataret prediction markets across crypto, sports and world events. Compare outcomes and prepare your next order.",
  openGraph: {
    siteName: "Kataret",
    title: "Kataret — The future is a market.",
    description:
      "Discover prediction markets across crypto, sports and world events with Kataret.",
    type: "website",
  },
};
export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en">
      <body>
        <a className="skip" href="#main">
          Skip to content
        </a>
        <Providers>
          <Header />
          <main id="main">{children}</main>
          <Footer />
        </Providers>
      </body>
    </html>
  );
}
