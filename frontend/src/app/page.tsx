"use client";
import Link from "next/link";
import {
  ArrowUpRight,
  ArrowRight,
  Layers,
  ScanLine,
  MoveUpRight,
} from "lucide-react";
import { motion } from "motion/react";
export default function Home() {
  return (
    <>
      <section className="hero">
        <div className="hero-copy">
          <div className="eyebrow">
            <span className="dot" /> A new perspective on outcomes
          </div>
          <h1>
            The future
            <br />
            is a <em>market.</em>
          </h1>
          <p>
            See the possibilities. Explore outcomes powered by Hyperliquid,
            built for Elysium.
          </p>
          <Link className="button primary" href="/markets">
            Explore markets <ArrowUpRight size={19} />
          </Link>
          <div className="hero-caption">
            Your curiosity. A world of outcomes.
          </div>
        </div>
        <motion.div
          initial={false}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.6 }}
          className="hero-visual"
        >
          <div className="orbit orbit-one" />
          <div className="orbit orbit-two" />
          <div className="visual-grain" />
          <span className="visual-label">THE OUTCOME IS OPEN.</span>
          <div className="future-sculpture">
            <span />
            <span />
            <span />
            <span />
            <span />
          </div>
          <Link href="/markets/62958" className="preview-card">
            <div className="preview-top">
              <span className="mini-icon">↗</span>
              <span>HISTORICAL MARKET PREVIEW</span>
              <ArrowUpRight size={16} />
            </div>
            <h2>
              xyz:XYZ100
              <br />
              26,460 threshold
            </h2>
            <div className="preview-outcomes">
              <span>
                template:Yes <ArrowRight size={16} />
              </span>
              <span>template:No</span>
            </div>
            <div className="preview-bottom">
              Mainnet · Outcome 62958 <span>View book</span>
            </div>
          </Link>
          <span className="visual-coordinate">EXPLORE WHAT’S POSSIBLE ↗</span>
        </motion.div>
      </section>
      <section className="market-invitation">
        <span className="eyebrow">A WORLD OF POSSIBILITIES</span>
        <div>
          <h2>
            Follow your conviction.
            <br />
            <span>Start with the evidence.</span>
          </h2>
          <Link href="/markets" className="text-link">
            Find a market <ArrowUpRight size={18} />
          </Link>
        </div>
        <div className="invitation-grid">
          <Link href="/markets?category=Crypto">
            <span className="category-art crypto-art">↗</span>
            <div>
              <h3>Crypto & markets</h3>
              <p>Price thresholds. Different perspectives.</p>
            </div>
            <ArrowUpRight />
          </Link>
          <Link href="/markets?network=testnet&category=Sports">
            <span className="category-art sports-art">◒</span>
            <div>
              <h3>Sport & competition</h3>
              <p>Explore the questions behind the game.</p>
            </div>
            <ArrowUpRight />
          </Link>
        </div>
      </section>
      <section id="how-it-works" className="how-section">
        <div>
          <span className="eyebrow">FROM QUESTION TO CLARITY</span>
          <h2>
            One question.
            <br />
            Every perspective.
          </h2>
        </div>
        <div className="steps">
          <article>
            <ScanLine />
            <h3>Find your question</h3>
            <p>
              Discover original market definitions and the actual labels for
              each outcome side.
            </p>
          </article>
          <article>
            <Layers />
            <h3>Look beneath the price</h3>
            <p>
              Inspect reported bids, asks and depth with exact calculations from
              the HIP-4 SDK.
            </p>
          </article>
          <article>
            <MoveUpRight />
            <h3>Know the source</h3>
            <p>
              Hyperliquid provides market observations. Elysium execution is
              under verification.
            </p>
          </article>
        </div>
      </section>
      <section className="faq-section">
        <h2>Before you explore.</h2>
        <div>
          {[
            [
              "Can I trade on Elysium today?",
              "Execution depends on verified asset and liquidity interoperability. This experience supports read-only exploration.",
            ],
            [
              "Where do these markets come from?",
              "The application uses historical Hyperliquid captures through the Go HIP-4 SDK. Each observation retains its source network.",
            ],
            [
              "What does a settlement report establish?",
              "It records a Hyperliquid HTTP observation. Authenticated settlement evidence for Elysium requires further verification.",
            ],
          ].map(([q, a]) => (
            <details key={q}>
              <summary>
                {q}
                <span>+</span>
              </summary>
              <p>{a}</p>
            </details>
          ))}
        </div>
      </section>
    </>
  );
}
