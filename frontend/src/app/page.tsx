"use client";
import Link from "next/link";
import { ArrowUpRight, Layers, ScanLine, MoveUpRight } from "lucide-react";
import { motion } from "motion/react";
import {
  FeaturedMarkets,
  HistoricalPreview,
} from "@/components/featured-markets";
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
            Discover prediction markets across crypto, sports and the events
            that matter to you.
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
          <HistoricalPreview />
          <span className="visual-coordinate">EXPLORE WHAT’S POSSIBLE ↗</span>
        </motion.div>
      </section>
      <FeaturedMarkets />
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
              Explore markets, compare outcomes and find the questions you
              follow.
            </p>
          </article>
          <article>
            <Layers />
            <h3>Look beneath the price</h3>
            <p>
              Compare prices, spreads and available liquidity before choosing an
              outcome.
            </p>
          </article>
          <article>
            <MoveUpRight />
            <h3>Make your choice</h3>
            <p>
              Choose an outcome and review your order details before any
              authorization.
            </p>
          </article>
        </div>
      </section>
      <section className="faq-section">
        <h2>Before you explore.</h2>
        <div>
          {[
            [
              "What is a prediction market?",
              "A market brings together different views on a future event. Each market defines its outcomes and how the result is decided.",
            ],
            [
              "How do I compare outcomes?",
              "Open a market to see both outcomes, compare prices and inspect the order book.",
            ],
            [
              "Can I review an order first?",
              "Yes. Choose your outcome, enter a price and quantity, and review the details. Trading availability is shown on each market.",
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
