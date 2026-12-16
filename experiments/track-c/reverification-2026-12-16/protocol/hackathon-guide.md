# Elysium Precompiles Hackathon - AI Builder Guide

Updated 16 December 2026 | [Hackathon on TAIKAI](https://taikai.network/en/kinetiq/hackathons/ElysiumPrecompilesHackathon/overview) | [Builder support on Telegram](https://t.me/+f-KBYEzeyzM0YTk1)

Build one app that solves a sponsor's challenge. Enter the Elysium main track too by showing how a precompile changes what your app can do. The main track awards $100,000 in cash and KNTQ.

**Every project must enter at least one sponsor bounty.** You can focus entirely on one or more bounties. Submit your project once and list every bounty you want judged. Each builder and each team may enter only one project.

## Start here with your coding assistant

Give your assistant this file and a short description of your idea. Try this prompt.

> Read the guide and the latest bounty briefs. Ask which sponsor problem I want to solve and whether I want to enter the main track. Map each requirement to a feature, a test and a piece of evidence for my submission. Propose the smallest working demo first. Check the network, interfaces and addresses against the linked docs. Flag anything you cannot verify. Before submitting, show me what is still missing.

Keep private keys, seed phrases, API keys and registration email addresses out of prompts, commits, videos and public submissions. Use testnet for initial development. Review transactions and deployments yourself.

## Dates and team setup

All times are US Eastern (ET, UTC-5 during the event). TAIKAI may show your local time.

| Milestone | Eastern time | UTC |
| --- | --- | --- |
| Registration scheduled to open | 15 Dec 2026, 10:00 | 15 Dec 2026, 15:00 |
| Registration and team changes close. Building starts | 21 Jan 2027, 00:00 | 21 Jan 2027, 05:00 |
| Main track and all bounties due | 4 Feb 2027, 23:59 | 5 Feb 2027, 04:59 |
| Screening starts | 5 Feb 2027, 00:00 | 5 Feb 2027, 05:00 |
| Final judging starts | 6 Feb 2027, 00:00 | 6 Feb 2027, 05:00 |
| Access repairs due | 6 Feb 2027, 23:59 | 7 Feb 2027, 04:59 |

Judging runs through 14 February. On 15 February, follow [@Enter_Elysium](https://x.com/Enter_Elysium) and [@Kinetiq_xyz](https://x.com/Kinetiq_xyz) on X for main-track results and confirmed bounty winners. Further bounty results will appear there as sponsors confirm them.

1. Each builder registers individually. Check the [Rules](https://taikai.network/en/kinetiq/hackathons/ElysiumPrecompilesHackathon/rules) for eligibility, team composition and licensing. Teams can have up to five builders.
2. When your team forms, submit your team name and the lead's TAIKAI profile through the [team lead form](https://docs.google.com/forms/d/e/1FAIpQLSdenr-FwPJM9VodprTGSk_gbFqJHxsQr_Su1TaStJIKl25-qA/viewform). To change leads before building starts, reuse the same team name and provide the new profile.
3. Bounty interests at registration are optional and editable. Check TAIKAI Updates for new briefs through the start of building. Your **final submission** determines which bounties you enter. Elysium shares the lead's registration email only with sponsors of the bounties named in that submission for coordination and award claims.

## Choose a bounty

Check [Bounties](https://taikai.network/en/kinetiq/hackathons/ElysiumPrecompilesHackathon/bounties) before planning and again before submitting. Each sponsor judges its own entries. A project that misses a main-track requirement can still qualify for a bounty if it meets that sponsor's requirements.

### Coingecko - Best DeFi Protocol Powered by the Coingecko API

Use Coingecko data to drive a meaningful product decision. For example, use pool liquidity to size a rebalance. Show the input, the decision and what the user sees when the input changes.

- Use your own Coingecko API key, the hackathon Analyst plan or the Coingecko MCP server. Document each endpoint and the feature or decision it powers.
- Include a working demo, a video of up to three minutes and a short write-up. Name the Coingecko bounty. Deployment is optional for this bounty alone.
- Judging covers integration depth (40%), product value and value accrual (30%), Elysium onchain data (20%), and execution and demo (10%).
- The top three Coingecko bounty teams each receive one year on the Analyst plan. The main-track partner rewards are awarded separately.

## Build on Elysium

For the main track, use at least one Elysium precompile and deploy your app on Elysium testnet or mainnet. For a bounty-only project, follow that sponsor's deployment requirements.

| Network | Chain ID | Public RPC | Explorer |
| --- | --- | --- | --- |
| Elysium testnet | 99801 | `https://testnet-rpc.elysium.kinetiq.xyz` | [Testnet explorer](https://elysium.kinetiq.xyz/testnet-explorer) |
| Elysium mainnet | 99901 | `https://rpc.elysium.kinetiq.xyz` | [Mainnet explorer](https://elysium.kinetiq.xyz/explorer) |

Both networks use HYPE for gas. See [network setup](https://elysium.kinetiq.xyz/docs/connecting-to-elysium), the [Alchemy testnet RPC](https://www.alchemy.com/rpc/elysium-testnet) and the [testnet faucet](https://elysium.kinetiq.xyz/testnet-faucet).

Check the chain ID before deployment. This read-only testnet request should return `0x185d9` (99801).

```sh
curl -sS https://testnet-rpc.elysium.kinetiq.xyz \
  -H 'Content-Type: application/json' \
  --data '{"jsonrpc":"2.0","id":1,"method":"eth_chainId","params":[]}'
```

1. Start with [Building on Elysium](https://elysium.kinetiq.xyz/docs/building-on-elysium). Confirm the feature is active on your chosen network and check the [contract addresses](https://elysium.kinetiq.xyz/docs/contract-addresses). Verify the interface and units before wiring it into your app.
2. Choose a [HyperCore market data](https://elysium.kinetiq.xyz/docs/hypercore-market-data) input such as a price, position or order book depth. Show which decision depends on it. Check the block height and timestamp and test how your app handles stale or unavailable data.
3. If the app sends actions to HyperCore, follow [Trading on HyperCore from Elysium](https://elysium.kinetiq.xyz/docs/trading-on-hypercore-from-elysium). Verify the outcome on HyperCore as well as the transaction on Elysium.
4. Save the deployment link and an example transaction. Record the input, expected behavior, actual result and relevant code path for your demo.

**Example project.** Build a vault that uses a Coingecko liquidity endpoint to cap a rebalance, then reads HyperCore order book depth through an Elysium precompile to adjust its size. Demonstrate a normal case and a thin market. Show each integration's contribution separately. Other ideas include a PropAMM that hedges inventory on Hyperliquid or a money market that tokenizes Hyperliquid positions.

## Tools and credits

See [Resources](https://taikai.network/en/kinetiq/hackathons/ElysiumPrecompilesHackathon/resources) for current offers, limits and instructions. Elysium emails resources to the lead's registration address. Claim each team offer once. Changing the lead keeps existing claims and allocations. If you form a team after distribution, use credits your members already received.

- **Infrastructure** - Alchemy offers $1,000 in RPC credits per team for 90 days. QuickNode offers two months on Scale.
- **Data** - Codex / Defined offers 9 million compute units per team. Coingecko offers one month of Analyst and Zerion offers one month of Builder. Blocktronics provides a shared pool of API credits worth 20,000 USDC.
- **Indexing and mentoring** - Goldsky offers $150 in credits initially and $100 in month two. Umia offers pitch and go-to-market feedback. QuickNode offers technical mentoring.

## How the main track is judged

At least two independent judges score each finalist from 1 to 10 on each criterion. A judge with a conflict sits out that project. The ranking uses the average of the participating judges' weighted totals. Ties go to the higher average Delivery score, then to the panel if still tied.

| Criterion | Weight | What your demo should answer |
| --- | ---: | --- |
| Delivery | 40% | How clearly and persuasively does the team pitch its product? Does the pitch effectively communicate the problem, the solution, and the value it creates? |
| Design Rationale | 25% | How well does the team justify its key design decisions? What trade-offs informed its choices about where to innovate and where to rely on established approaches? |
| Usefulness | 25% | Who needs the product, and why would they use it? A clear go-to-market strategy demonstrating how the team intends to reach those users will carry additional weight within this criterion. |
| Intuitiveness | 10% | Can first-time users, including the judges, navigate the app and use its core features without extensive guidance? |

First, second and third place earn $50,000, $30,000 and $20,000 respectively, split equally by US dollar value between cash and KNTQ. See [Prizes](https://taikai.network/en/kinetiq/hackathons/ElysiumPrecompilesHackathon/prizes) for partner benefits. After winners complete identity verification, Elysium shares the payout schedule directly. Main-track finalist leads receive scores and anonymized feedback by 22 February.

## Final submission checklist

Use the [Overview](https://taikai.network/en/kinetiq/hackathons/ElysiumPrecompilesHackathon/overview) and [FAQs](https://taikai.network/en/kinetiq/hackathons/ElysiumPrecompilesHackathon/faqs) to check your submission. No live presentation is required.

- [ ] Submit one project. Name the lead, link their TAIKAI profile and list each contributor's role. Keep email addresses private.
- [ ] Say whether you're entering the main track. List at least one bounty and include the evidence requested by every sponsor you choose.
- [ ] Explain the user problem, what you built and what each integration contributes. Separate pre-existing work from what you completed during the build window.
- [ ] Link a working demo with steps to try one complete action. Attach a video no longer than three minutes.
- [ ] For the main track, give the network, deployment link, example transaction and evidence of how a precompile changes the app's behavior.
- [ ] For the main track, link the source repository and build-window commits. For private repos, grant read access to both the Elysium team and main-track judges. Check each bounty brief for sponsor access requirements.
- [ ] Test public links while signed out and verify private permissions. Submit by **4 February 2027 at 11:59 p.m. ET**.

If reviewers find a broken link, Elysium will email the team lead. Submissions are locked on 5-6 February. Restore access or reply to that email with a corrected link to the original submission by **6 February at 11:59 p.m. ET**. No new features or code changes are allowed after submission closes.
